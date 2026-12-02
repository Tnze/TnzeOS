// Package rootfs provides the base file tree of a TnzeOS rootfs and a build
// package that installs it.
//
// The tree is carried as a tar archive so that modes, symlinks and FIFOs are
// preserved even though a plain Go byte stream or fs.FS cannot represent them.
// The archive is extracted inside the build container, so the build host never
// has to create the files or set their permission bits.
package rootfs

import (
	"archive/tar"
	"bytes"
	"crypto/sha3"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"io/fs"
	"os"
	"path"
	"strings"
	"time"

	"github.com/Tnze/TnzeOS/build"
)

// File is one entry in the base rootfs tree.
//
// Mode carries both the file type and the permission bits:
//
//	fs.ModeDir | 0o755               directory
//	fs.ModeSymlink | 0o777           symlink, with Link as the target
//	fs.ModeNamedPipe | 0o644         FIFO
//	0o755                            regular executable
//	0o644                            regular file
//
// Use fs.ModeSticky, fs.ModeSetuid and fs.ModeSetgid for the special bits.
type File struct {
	// Path is the slash-separated path relative to the rootfs root.
	Path string
	Mode fs.FileMode
	// Data is the contents of a regular file.
	Data string
	// Link is the target of a symlink.
	Link string
}

// Base is the basic environment laid over the target runtime packages. It can
// be modified or replaced by callers that need a different base environment.
type Base struct {
	Files []File
}

// Tar serializes the tree into a tar archive. Entries are written in the order
// of Base.Files, which must list a directory before its children.
func (b *Base) Tar() ([]byte, error) {
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	for _, f := range b.Files {
		if err := writeFile(tw, f); err != nil {
			return nil, fmt.Errorf("rootfs: %s: %w", f.Path, err)
		}
	}
	if err := tw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// Hash returns a stable identity for the tree. It is used as the package
// configuration, so changing a file changes the package hash.
func (b *Base) Hash() string {
	h := sha3.New256()
	for _, f := range b.Files {
		hashString(h, f.Path)
		var mode [4]byte
		binary.BigEndian.PutUint32(mode[:], uint32(f.Mode))
		h.Write(mode[:])
		hashString(h, f.Data)
		hashString(h, f.Link)
	}
	return hex.EncodeToString(h.Sum(nil))
}

func hashString(h hash.Hash, s string) {
	var length [8]byte
	binary.BigEndian.PutUint64(length[:], uint64(len(s)))
	h.Write(length[:])
	io.WriteString(h, s)
}

func writeFile(tw *tar.Writer, f File) error {
	name, err := cleanPath(f.Path)
	if err != nil {
		return err
	}
	hdr := &tar.Header{
		Name:    name,
		Mode:    unixMode(f.Mode),
		Uid:     0,
		Gid:     0,
		Uname:   "root",
		Gname:   "root",
		ModTime: time.Unix(0, 0),
	}

	switch {
	case f.Mode.IsDir():
		hdr.Typeflag = tar.TypeDir
		hdr.Name = strings.TrimSuffix(hdr.Name, "/") + "/"
	case f.Mode&fs.ModeSymlink != 0:
		if f.Link == "" {
			return errors.New("symlink has no target")
		}
		hdr.Typeflag = tar.TypeSymlink
		hdr.Linkname = f.Link
	case f.Mode&fs.ModeNamedPipe != 0:
		hdr.Typeflag = tar.TypeFifo
	case f.Mode&fs.ModeDevice != 0:
		return errors.New("device nodes are not supported")
	default:
		hdr.Typeflag = tar.TypeReg
		hdr.Size = int64(len(f.Data))
	}

	if err := tw.WriteHeader(hdr); err != nil {
		return err
	}
	if hdr.Typeflag == tar.TypeReg && len(f.Data) > 0 {
		_, err := io.WriteString(tw, f.Data)
		return err
	}
	return nil
}

func cleanPath(name string) (string, error) {
	name = strings.TrimPrefix(name, "/")
	name = path.Clean(name)
	if name == "." || name == ".." || strings.HasPrefix(name, "../") {
		return "", fmt.Errorf("invalid path %q", name)
	}
	return name, nil
}

// unixMode converts fs.FileMode to the permission bits stored in a tar header.
func unixMode(m fs.FileMode) int64 {
	mode := int64(m.Perm())
	if m&fs.ModeSetuid != 0 {
		mode |= 0o4000
	}
	if m&fs.ModeSetgid != 0 {
		mode |= 0o2000
	}
	if m&fs.ModeSticky != 0 {
		mode |= 0o1000
	}
	return mode
}

// Pkg installs a Base tree as an ordinary package. Its Bytes are written to a
// temporary tar archive and extracted inside the container, so the build host
// does not need to set permissions itself.
//
// Pkg is intentionally small and replaceable: callers can substitute another
// build.Pkg that produces the same base tree to override the environment.
type Pkg struct {
	// Base provides tar inside the build container.
	Base build.Pkg `dep-type:"build" dep-name:"base"`

	// Files is the tree to install.
	Files *Base
	// Name overrides the package name used in the output path.
	Name string
	// Version overrides the package version.
	Version string
}

// Descriptor implements [build.Pkg].
func (p *Pkg) Descriptor() *build.PkgDesc {
	name := p.Name
	if name == "" {
		name = "rootfs-base"
	}
	version := p.Version
	if version == "" {
		version = "1.0.0"
	}
	desc := build.Descriptor(name, version, build.CategoryDefault, p)
	if p.Files != nil {
		desc.Config = p.Files.Hash()
	}
	return desc
}

// Evaluate implements [build.Pkg].
func (p *Pkg) Evaluate(ctx build.BuildContext) error {
	if p.Files == nil {
		return errors.New("rootfs: base package has no files")
	}
	data, err := p.Files.Tar()
	if err != nil {
		return err
	}

	f, err := os.CreateTemp("", "tnze-rootfs-base-*.tar")
	if err != nil {
		return err
	}
	name := f.Name()
	defer os.Remove(name)
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}

	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	ctx.SetEnv("LD_LIBRARY_PATH", "/usr/lib64:/usr/lib")
	input, err := ctx.Input(name)
	if err != nil {
		return err
	}
	return ctx.Run("tar", "--no-same-owner", "--preserve-permissions", "-xf", input, "-C", ctx.Output())
}

var _ build.Pkg = (*Pkg)(nil)
