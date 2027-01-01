package exec

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestCleanupDirRemovesZeroModeOverlayWorkDir(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("directory permissions are not enforced on Windows")
	}

	dir := filepath.Join(t.TempDir(), "input-work-1")
	work := filepath.Join(dir, "work")
	if err := os.MkdirAll(work, 0o755); err != nil {
		t.Fatalf("MkdirAll() = %v", err)
	}
	// overlayfs leaves "#<hex>" temporary whiteouts inside its mode 0000 work dir.
	if err := os.WriteFile(filepath.Join(work, "#13b"), nil, 0o600); err != nil {
		t.Fatalf("WriteFile() = %v", err)
	}
	if err := os.Chmod(work, 0); err != nil {
		t.Fatalf("Chmod() = %v", err)
	}
	t.Cleanup(func() {
		// Best effort so t.TempDir cleanup can remove the tree if the test fails.
		_ = os.Chmod(work, 0o700)
	})

	if err := cleanupDir(dir); err != nil {
		t.Fatalf("cleanupDir() = %v, want nil", err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("ReadDir() = %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("cleanupDir() left %d entries behind, want empty dir", len(entries))
	}
}

func TestForceRemoveAllMissingPath(t *testing.T) {
	if err := forceRemoveAll(filepath.Join(t.TempDir(), "does-not-exist")); err != nil {
		t.Fatalf("forceRemoveAll() = %v, want nil", err)
	}
}
