package main

import (
	"archive/tar"
	"compress/gzip"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// packRootfs packs the rootfs tree at srcDir into dir and returns the archive
// path. The archive contains the rootfs contents, not a top-level directory,
// so it can be extracted directly at the target mount point.
func packRootfs(srcDir, dir, name, format string) (string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	switch format {
	case "tar":
		dst := filepath.Join(dir, name+".tar")
		return dst, writeTar(srcDir, dst, false)
	case "tar.gz":
		dst := filepath.Join(dir, name+".tar.gz")
		return dst, writeTar(srcDir, dst, true)
	case "erofs":
		dst := filepath.Join(dir, name+".erofs")
		return dst, writeErofs(srcDir, dst)
	default:
		return "", fmt.Errorf("unknown rootfs format %q", format)
	}
}

// writeTar writes a reproducible tar archive of srcDir. Ownership is forced to
// root and timestamps are fixed, because the build outputs belong to the user
// running the build, not to the target's root account.
func writeTar(srcDir, dst string, compress bool) (err error) {
	f, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer func() {
		if cerr := f.Close(); err == nil {
			err = cerr
		}
	}()

	var w io.Writer = f
	if compress {
		gz := gzip.NewWriter(f)
		gz.Header.ModTime = time.Unix(0, 0)
		gz.Header.OS = 255
		w = gz
		defer func() {
			if cerr := gz.Close(); err == nil {
				err = cerr
			}
		}()
	}

	tw := tar.NewWriter(w)
	defer func() {
		if cerr := tw.Close(); err == nil {
			err = cerr
		}
	}()
	return writeTarTree(tw, srcDir)
}

func writeTarTree(tw *tar.Writer, srcDir string) error {
	return filepath.WalkDir(srcDir, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(srcDir, path)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}

		info, err := d.Info()
		if err != nil {
			return err
		}
		var link string
		if info.Mode()&os.ModeSymlink != 0 {
			link, err = os.Readlink(path)
			if err != nil {
				return err
			}
		}
		hdr, err := tar.FileInfoHeader(info, link)
		if err != nil {
			return fmt.Errorf("%s: %w", rel, err)
		}
		hdr.Name = filepath.ToSlash(rel)
		if info.IsDir() {
			hdr.Name += "/"
		}
		hdr.Uid, hdr.Gid = 0, 0
		hdr.Uname, hdr.Gname = "root", "root"
		hdr.ModTime = time.Unix(0, 0)
		hdr.AccessTime = time.Time{}
		hdr.ChangeTime = time.Time{}

		if err := tw.WriteHeader(hdr); err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		file, err := os.Open(path)
		if err != nil {
			return err
		}
		_, copyErr := io.Copy(tw, file)
		closeErr := file.Close()
		if copyErr != nil {
			return copyErr
		}
		return closeErr
	})
}

// writeErofs builds an EROFS image with the host mkfs.erofs. erofs-utils is not
// part of the prebuilt host set, so the tool has to be installed on the build
// machine.
func writeErofs(srcDir, dst string) error {
	tool, err := exec.LookPath("mkfs.erofs")
	if err != nil {
		return fmt.Errorf("mkfs.erofs not found; install erofs-utils to build an erofs image: %w", err)
	}

	args := make([]string, 0, 4)
	if erofsHasOption(tool, "--all-root") {
		args = append(args, "--all-root")
	} else {
		slog.Warn("mkfs.erofs does not support --all-root; files may keep the builder's ownership")
	}
	args = append(args, dst, srcDir)

	cmd := exec.Command(tool, args...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("mkfs.erofs: %w", err)
	}
	return nil
}

// erofsHasOption reports whether mkfs.erofs understands opt. Older versions
// lack --all-root, which is only needed to normalize the image ownership.
func erofsHasOption(tool, opt string) bool {
	out, _ := exec.Command(tool, "--help").CombinedOutput()
	return strings.Contains(string(out), opt)
}
