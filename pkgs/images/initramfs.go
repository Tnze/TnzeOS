package images

import (
	"fmt"
	"strings"

	"github.com/Tnze/TnzeOS/build"
)

// Supported initramfs compression names. "none" produces an uncompressed
// cpio archive.
const (
	InitramfsNone  = "none"
	InitramfsGzip  = "gzip"
	InitramfsBzip2 = "bzip2"
	InitramfsXZ    = "xz"
	InitramfsLZMA  = "lzma"
	InitramfsZstd  = "zstd"
	InitramfsLZip  = "lzip"
)

type initramfsCompressor struct {
	pkg     string
	command string
	ext     string
}

func initramfsCompressorFor(compression string) (initramfsCompressor, error) {
	switch strings.ToLower(strings.TrimSpace(compression)) {
	case "", InitramfsGzip:
		return initramfsCompressor{pkg: "gzip", command: "gzip -9", ext: ".gz"}, nil
	case InitramfsBzip2:
		return initramfsCompressor{pkg: "bzip2", command: "bzip2 -9", ext: ".bz2"}, nil
	case InitramfsXZ:
		// The kernel XZ decoder only understands CRC32 checks.
		return initramfsCompressor{pkg: "xz", command: "xz -9 --check=crc32", ext: ".xz"}, nil
	case InitramfsLZMA:
		return initramfsCompressor{pkg: "xz", command: "xz --format=lzma -9", ext: ".lzma"}, nil
	case InitramfsZstd:
		return initramfsCompressor{pkg: "zstd", command: "zstd -19", ext: ".zst"}, nil
	case InitramfsLZip:
		return initramfsCompressor{pkg: "clzip", command: "clzip -9 -c", ext: ".lz"}, nil
	case InitramfsNone:
		return initramfsCompressor{ext: ".cpio"}, nil
	default:
		return initramfsCompressor{}, fmt.Errorf("fs: unsupported initramfs compression %q", compression)
	}
}

// InitramfsPkg builds a cpio initramfs from the files of its Pkgs. The
// packages are installed into /sysroot, which becomes the root of the
// initramfs. Compression selects the compressor applied to the cpio stream;
// the default is gzip.
type InitramfsPkg struct {
	Bash       build.Pkg
	FindUtils  build.Pkg
	Cpio       build.Pkg
	Compressor build.Pkg

	Compression string

	PkgName    string
	PkgVersion string
	Pkgs       []build.Pkg
}

func NewInitramfs(hostPkgs build.PkgProvider, compression string, pkgs ...build.Pkg) (*InitramfsPkg, error) {
	bashPkg, err := build.Require[build.Pkg](hostPkgs, "bash")
	if err != nil {
		return nil, err
	}
	findPkg, err := build.Require[build.Pkg](hostPkgs, "findutils")
	if err != nil {
		return nil, err
	}
	cpioPkg, err := build.Require[build.Pkg](hostPkgs, "cpio")
	if err != nil {
		return nil, err
	}
	comp, err := initramfsCompressorFor(compression)
	if err != nil {
		return nil, err
	}
	var compressorPkg build.Pkg
	if comp.pkg != "" {
		compressorPkg, err = build.Require[build.Pkg](hostPkgs, comp.pkg)
		if err != nil {
			return nil, err
		}
	}
	if strings.TrimSpace(compression) == "" {
		compression = InitramfsGzip
	}
	return &InitramfsPkg{
		Bash:        bashPkg,
		FindUtils:   findPkg,
		Cpio:        cpioPkg,
		Compressor:  compressorPkg,
		Compression: compression,
		PkgName:     "initramfs",
		PkgVersion:  "1",
		Pkgs:        pkgs,
	}, nil
}

// Category implements [build.Pkg].
func (i *InitramfsPkg) Category() build.PkgCategory { return build.CategoryDefault }

// Payloads implements [build.PayloadPkg].
func (i *InitramfsPkg) Payloads() []build.Pkg { return i.Pkgs }

// ArtifactKind implements [compliance.ArtifactKindPkg].
func (i *InitramfsPkg) ArtifactKind() string { return "initramfs" }

// Evaluate implements [build.Pkg].
func (i *InitramfsPkg) Evaluate(ctx build.BuildContext) error {
	comp, err := initramfsCompressorFor(i.Compression)
	if err != nil {
		return err
	}

	ctx.InstallBuild(i.Bash)
	ctx.InstallBuild(i.FindUtils)
	ctx.InstallBuild(i.Cpio)
	if comp.pkg != "" {
		if i.Compressor == nil {
			return fmt.Errorf("fs: initramfs compression %q requires a compressor package", i.Compression)
		}
		ctx.InstallBuild(i.Compressor)
	}
	for _, pkg := range i.Pkgs {
		ctx.InstallSysroot(pkg)
	}

	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")

	cmd := "set -euo pipefail; cd /sysroot; find . -print0 | cpio --null -o --format=newc --owner=0:0"
	if comp.command != "" {
		cmd += " | " + comp.command
	}
	cmd += " > /output/initramfs.cpio" + comp.ext
	return ctx.Run("mkinitramfs", "bash", "-c", cmd)
}

// Name implements [build.Pkg].
func (i *InitramfsPkg) Name() string { return i.PkgName }

// Version implements [build.Pkg].
func (i *InitramfsPkg) Version() string { return i.PkgVersion }

var _ build.Pkg = (*InitramfsPkg)(nil)
