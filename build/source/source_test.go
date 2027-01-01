package source_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/Tnze/TnzeOS/build/source"
	"github.com/Tnze/TnzeOS/bundles/bootstrap"
)

func TestFetchLatestFromIndex(t *testing.T) {
	idxPath := filepath.Join("..", "..", "target", "index.json")
	if _, err := os.Stat(idxPath); err != nil {
		t.Skip("target/index.json not present")
	}

	prebuilts, err := bootstrap.FromPrebuilts(filepath.Join("..", "..", "target", "prebuilts"))
	if err != nil {
		t.Skipf("prebuilts not available: %v", err)
	}

	targetDir := t.TempDir()
	if n := copyMatchingTarballs(t, filepath.Join(targetDir, "dl"), "bash-"); n == 0 {
		t.Skip("target/dl bash tarball not present")
	}
	sm, err := source.NewSourceManager(targetDir, prebuilts, source.WithIndex(idxPath))
	if err != nil {
		t.Fatalf("NewSourceManager: %v", err)
	}

	pkg, err := sm.Fetch("bash")
	if err != nil {
		t.Fatalf("Fetch bash: %v", err)
	}
	if pkg.PkgName != "bash" || pkg.Version() == "" {
		t.Fatalf("bad pkg: %+v", pkg)
	}
	t.Logf("bash -> %s", pkg.Path)

	pkg2, err := sm.Fetch("bash")
	if err != nil {
		t.Fatalf("second Fetch bash: %v", err)
	}
	if pkg2 != pkg {
		t.Fatalf("Fetch is not deduped: %p vs %p", pkg, pkg2)
	}

	pkg3, err := sm.FetchVersion("bash", "99.0.0")
	if err == nil {
		t.Fatalf("FetchVersion for nonexistent version should fail, got %s", pkg3.Version())
	}

	if err := sm.Download(context.Background()); err != nil {
		t.Fatalf("Download: %v", err)
	}

	dest := filepath.Join(targetDir, "dl", filepath.Base(pkg.Path))
	if _, err := os.Stat(dest); err != nil {
		t.Fatalf("tarball not in dl dir: %v", err)
	}
	if pkg.Hash == ([32]byte{}) {
		t.Fatalf("hash not filled")
	}
	t.Logf("downloaded %s (%d bytes), hash %x", dest, func() int64 { fi, _ := os.Stat(dest); return fi.Size() }(), pkg.Hash)
}

func TestFilename(t *testing.T) {
	cases := []struct {
		name, version, rawURL, want string
	}{
		{"bash", "5.3", "https://ftp.gnu.org/gnu/bash/bash-5.3.tar.gz", "bash-5.3.tar.gz"},
		{"glibc", "2.44", "https://ftp.gnu.org/gnu/glibc/glibc-2.44.tar.xz", "glibc-2.44.tar.xz"},
		{"ninja", "1.13.2", "https://github.com/ninja-build/ninja/archive/refs/tags/v1.13.2.tar.gz", "ninja-1.13.2.tar.gz"},
		{"systemd", "263", "https://github.com/systemd/systemd/archive/refs/tags/v263.tar.gz", "systemd-263.tar.gz"},
		{"sqlite", "3.54.1", "https://www.sqlite.org/2026/sqlite-autoconf-3540100.tar.gz", "sqlite-3.54.1.tar.gz"},
		{"Python", "3.15.2", "https://www.python.org/ftp/python/3.15.2/Python-3.15.2.tar.xz", "Python-3.15.2.tar.xz"},
	}
	for _, c := range cases {
		if got := source.Filename(c.name, c.version, c.rawURL); got != c.want {
			t.Errorf("Filename(%q, %q, %q) = %q, want %q", c.name, c.version, c.rawURL, got, c.want)
		}
	}
}
