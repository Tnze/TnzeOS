package rootfs

import (
	"archive/tar"
	"bytes"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestTarPreservesModes(t *testing.T) {
	b := &Base{Files: []File{
		{Path: "tmp", Mode: fs.ModeDir | 0o777 | fs.ModeSticky},
		{Path: "etc", Mode: fs.ModeDir | 0o755},
		{Path: "etc/shadow", Mode: 0o600, Data: "secret\n"},
		{Path: "usr/bin/tool", Mode: 0o755, Data: "#!/bin/sh\n"},
		{Path: "bin", Mode: fs.ModeSymlink | 0o777, Link: "usr/bin"},
		{Path: "fifo", Mode: fs.ModeNamedPipe | 0o644},
	}}
	data, err := b.Tar()
	if err != nil {
		t.Fatalf("Tar: %v", err)
	}

	headers := readTar(t, data)
	checkMode(t, headers, "tmp/", tar.TypeDir, 0o1777)
	checkMode(t, headers, "etc/", tar.TypeDir, 0o755)
	checkMode(t, headers, "etc/shadow", tar.TypeReg, 0o600)
	checkMode(t, headers, "usr/bin/tool", tar.TypeReg, 0o755)
	checkMode(t, headers, "bin", tar.TypeSymlink, 0o777)
	checkMode(t, headers, "fifo", tar.TypeFifo, 0o644)

	if got := headers["bin"].Linkname; got != "usr/bin" {
		t.Fatalf("bin link = %q, want usr/bin", got)
	}
	if got := headers["etc/shadow"].Uname; got != "root" {
		t.Fatalf("shadow owner = %q, want root", got)
	}
}

func TestTarExtractsWithModes(t *testing.T) {
	tarTool, err := exec.LookPath("tar")
	if err != nil {
		t.Skip("tar is not installed")
	}
	b := &Base{Files: []File{
		{Path: "tmp", Mode: fs.ModeDir | 0o777 | fs.ModeSticky},
		{Path: "etc", Mode: fs.ModeDir | 0o755},
		{Path: "etc/shadow", Mode: 0o600, Data: "secret\n"},
		{Path: "usr", Mode: fs.ModeDir | 0o755},
		{Path: "usr/bin", Mode: fs.ModeDir | 0o755},
		{Path: "usr/bin/tool", Mode: 0o755, Data: "#!/bin/sh\n"},
		{Path: "bin", Mode: fs.ModeSymlink | 0o777, Link: "usr/bin"},
		{Path: "fifo", Mode: fs.ModeNamedPipe | 0o644},
	}}
	data, err := b.Tar()
	if err != nil {
		t.Fatalf("Tar: %v", err)
	}

	dir := t.TempDir()
	archive := filepath.Join(t.TempDir(), "base.tar")
	if err := os.WriteFile(archive, data, 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(tarTool, "--no-same-owner", "--preserve-permissions", "-xf", archive, "-C", dir)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("tar -xf: %v\n%s", err, out)
	}

	info, err := os.Lstat(filepath.Join(dir, "tmp"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o777 || info.Mode()&os.ModeSticky == 0 {
		t.Errorf("/tmp mode = %v, want 1777", info.Mode())
	}

	info, err = os.Lstat(filepath.Join(dir, "etc/shadow"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("/etc/shadow mode = %v, want 0600", info.Mode())
	}

	info, err = os.Lstat(filepath.Join(dir, "usr/bin/tool"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o755 {
		t.Errorf("tool mode = %v, want 0755", info.Mode())
	}

	if target, err := os.Readlink(filepath.Join(dir, "bin")); err != nil || target != "usr/bin" {
		t.Errorf("/bin = %q, %v", target, err)
	}

	info, err = os.Lstat(filepath.Join(dir, "fifo"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode()&os.ModeNamedPipe == 0 {
		t.Errorf("fifo mode = %v, want a named pipe", info.Mode())
	}
}

func TestHashCoversContentAndMode(t *testing.T) {
	base := func(data string, mode fs.FileMode) string {
		return (&Base{Files: []File{{Path: "a", Mode: mode, Data: data}}}).Hash()
	}
	if base("1", 0o644) == base("2", 0o644) {
		t.Fatal("hash does not cover file contents")
	}
	if base("1", 0o644) == base("1", 0o600) {
		t.Fatal("hash does not cover file modes")
	}
	if base("1", 0o644) != base("1", 0o644) {
		t.Fatal("hash is not stable")
	}
}

func TestTarRejectsEscapingPaths(t *testing.T) {
	for _, path := range []string{"../x", "/", "."} {
		_, err := (&Base{Files: []File{{Path: path, Mode: 0o644}}}).Tar()
		if err == nil {
			t.Errorf("Tar accepted path %q", path)
		}
	}
}

func TestPkgDescriptor(t *testing.T) {
	p := &Pkg{Files: &Base{Files: []File{{Path: "a", Mode: 0o644, Data: "x"}}}}
	desc := p.Descriptor()
	if desc.Name != "rootfs-base" {
		t.Fatalf("name = %q, want rootfs-base", desc.Name)
	}
	if desc.Config == "" {
		t.Fatal("descriptor has no config hash")
	}
	q := &Pkg{Files: &Base{Files: []File{{Path: "a", Mode: 0o644, Data: "y"}}}}
	if desc.Config == q.Descriptor().Config {
		t.Fatal("descriptor hash does not cover the file tree")
	}
}

func readTar(t *testing.T, data []byte) map[string]*tar.Header {
	t.Helper()
	headers := make(map[string]*tar.Header)
	tr := tar.NewReader(bytes.NewReader(data))
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		hdrCopy := *hdr
		headers[hdr.Name] = &hdrCopy
	}
	return headers
}

func checkMode(t *testing.T, headers map[string]*tar.Header, name string, wantType byte, wantMode int64) {
	t.Helper()
	hdr, ok := headers[name]
	if !ok {
		t.Fatalf("archive does not contain %q", name)
	}
	if hdr.Typeflag != wantType {
		t.Errorf("%s type = %v, want %v", name, hdr.Typeflag, wantType)
	}
	if hdr.Mode&0o7777 != wantMode {
		t.Errorf("%s mode = %#o, want %#o", name, hdr.Mode&0o7777, wantMode)
	}
}
