package bootstrap

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/Tnze/TnzeOS/build/source"
)

func TestFromSourceWithoutPrunedPackages(t *testing.T) {
	prebuiltDir := filepath.Join("..", "..", "target", "prebuilts")
	if _, err := os.Stat(prebuiltDir); err != nil {
		t.Skip("prebuilts not available")
	}
	prebuilts, err := FromPrebuilts(prebuiltDir)
	if err != nil {
		t.Skipf("prebuilts not available: %v", err)
	}

	idxPath := filepath.Join("..", "..", "target", "index.json")
	if _, err := os.Stat(idxPath); err != nil {
		t.Skip("index not available")
	}
	sm, err := source.NewSourceManager(t.TempDir(), prebuilts, source.WithIndex(idxPath))
	if err != nil {
		t.Fatalf("NewSourceManager: %v", err)
	}

	bundle, err := FromSource(prebuilts, sm, &BundleOptions{Arch: runtime.GOARCH})
	if err != nil {
		t.Fatalf("FromSource: %v", err)
	}

	names := make(map[string]bool)
	for pkg := range bundle.AllPkgs() {
		names[pkg.Name()] = true
	}
	for _, removed := range []string{
		"python", "openssl", "zlib", "libffi", "ncurses",
		"readline", "sqlite", "gdbm", "zstd", "clzip",
	} {
		if names[removed] {
			t.Errorf("pruned package %q is still in the bootstrap bundle", removed)
		}
	}
	for _, kept := range []string{
		"linux-headers", "glibc", "binutils", "gcc",
		"gmp", "mpfr", "mpc", "bash", "coreutils",
		"make", "m4", "bison", "tar", "gzip", "xz", "bzip2",
	} {
		if !names[kept] {
			t.Errorf("bootstrap bundle is missing %q", kept)
		}
	}
}
