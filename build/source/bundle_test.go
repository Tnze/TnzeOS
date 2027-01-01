package source_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/Tnze/TnzeOS/build/source"
	"github.com/Tnze/TnzeOS/pkgs/bundles/bootstrap"
)

func TestBundleRoundTrip(t *testing.T) {
	idxPath := filepath.Join("..", "..", "target", "index.json")
	if _, err := os.Stat(idxPath); err != nil {
		t.Skip("target/index.json not present")
	}

	prebuilts, err := bootstrap.FromPrebuilts(filepath.Join("..", "..", "target", "prebuilts"))
	if err != nil {
		t.Skipf("prebuilts not available: %v", err)
	}

	targetDir := t.TempDir()
	sm, err := source.NewSourceManager(targetDir, prebuilts, source.WithIndex(idxPath))
	if err != nil {
		t.Fatalf("NewSourceManager: %v", err)
	}

	if _, err := sm.Fetch("bash"); err != nil {
		t.Fatalf("Fetch bash: %v", err)
	}
	if _, err := sm.Fetch("zlib"); err != nil {
		t.Fatalf("Fetch zlib: %v", err)
	}

	bundleDir := filepath.Join(t.TempDir(), "bundle")
	if err := sm.GenerateBundle(context.Background(), bundleDir); err != nil {
		t.Fatalf("GenerateBundle: %v", err)
	}

	var meta struct {
		SchemaVersion int `json:"schema_version"`
		Packages      []struct {
			Name     string `json:"name"`
			Version  string `json:"version"`
			Filename string `json:"filename"`
			URL      string `json:"url"`
			Hash     string `json:"hash"`
		} `json:"packages"`
	}
	data, err := os.ReadFile(filepath.Join(bundleDir, "metadata.json"))
	if err != nil {
		t.Fatalf("read metadata: %v", err)
	}
	if err := json.Unmarshal(data, &meta); err != nil {
		t.Fatalf("parse metadata: %v", err)
	}
	if len(meta.Packages) != 2 {
		t.Fatalf("metadata has %d packages, want 2", len(meta.Packages))
	}
	for _, p := range meta.Packages {
		if p.Filename == "" || p.URL == "" || p.Hash == "" {
			t.Errorf("metadata entry incomplete: %+v", p)
		}
		if _, err := os.Stat(filepath.Join(bundleDir, p.Filename)); err != nil {
			t.Errorf("tarball missing in bundle: %s", err)
		}
		t.Logf("bundle: %s %s %s", p.Name, p.Version, p.Filename)
	}

	dlDir := filepath.Join(t.TempDir(), "dl2")
	if err := os.MkdirAll(dlDir, 0o755); err != nil {
		t.Fatal(err)
	}
	sm2, err := source.NewSourceManager(filepath.Dir(dlDir), prebuilts, source.WithBundle(bundleDir))
	if err != nil {
		t.Fatalf("NewSourceManager bundle: %v", err)
	}
	pkg, err := sm2.Fetch("bash")
	if err != nil {
		t.Fatalf("bundle Fetch bash: %v", err)
	}
	if err := sm2.Download(context.Background()); err != nil {
		t.Fatalf("bundle Download: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dlDir, filepath.Base(pkg.Path))); err != nil {
		t.Fatalf("tarball not copied to dl: %v", err)
	}

	if _, err := sm2.Fetch("glibc"); err == nil {
		t.Fatalf("bundle Fetch of absent package should fail")
	}
	t.Log("bundle round trip OK")
}
