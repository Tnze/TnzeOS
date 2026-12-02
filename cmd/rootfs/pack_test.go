package main

import (
	"archive/tar"
	"bytes"
	"io"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func TestWriteTar(t *testing.T) {
	src := t.TempDir()
	writeTestFile(t, filepath.Join(src, "etc", "passwd"), []byte("root:x:0:0\n"), 0o644)
	writeTestFile(t, filepath.Join(src, "usr", "bin", "sh"), []byte("#!/bin/sh\n"), 0o755)
	if err := os.Symlink("usr/bin/sh", filepath.Join(src, "sh")); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(filepath.Join(src, "fifo"), 0o644); err != nil {
		t.Fatal(err)
	}

	dst := filepath.Join(t.TempDir(), "rootfs.tar")
	if err := writeTar(src, dst, false); err != nil {
		t.Fatalf("writeTar: %v", err)
	}

	headers := readTar(t, dst)
	if got := headers["etc/passwd"]; got == nil {
		t.Fatal("archive does not contain etc/passwd")
	} else if got.Uid != 0 || got.Gid != 0 || got.Uname != "root" {
		t.Fatalf("etc/passwd ownership = %d:%d %q", got.Uid, got.Gid, got.Uname)
	}
	if got := headers["sh"]; got == nil || got.Linkname != "usr/bin/sh" {
		t.Fatalf("symlink entry = %+v", got)
	}
	if got := headers["fifo"]; got == nil || got.Typeflag != tar.TypeFifo {
		t.Fatalf("fifo entry = %+v", got)
	}
	if got := headers["etc/"]; got == nil || got.Typeflag != tar.TypeDir {
		t.Fatalf("directory entry = %+v", got)
	}
}

func TestWriteTarGzip(t *testing.T) {
	src := t.TempDir()
	writeTestFile(t, filepath.Join(src, "hello"), []byte("hello\n"), 0o644)

	dst := filepath.Join(t.TempDir(), "rootfs.tar.gz")
	if err := writeTar(src, dst, true); err != nil {
		t.Fatalf("writeTar: %v", err)
	}
	data, err := os.ReadFile(dst)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(data, []byte{0x1f, 0x8b}) {
		t.Fatal("archive is not gzip compressed")
	}
}

func writeTestFile(t *testing.T, path string, data []byte, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, mode); err != nil {
		t.Fatal(err)
	}
}

func readTar(t *testing.T, path string) map[string]*tar.Header {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	headers := make(map[string]*tar.Header)
	tr := tar.NewReader(f)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		headers[hdr.Name] = hdr
	}
	return headers
}
