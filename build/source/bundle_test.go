package source_test

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Tnze/TnzeOS/build/source"
	"github.com/Tnze/TnzeOS/bundles/bootstrap"
)

func copyMatchingTarballs(t *testing.T, dstDir string, prefixes ...string) int {
	t.Helper()
	srcDir := filepath.Join("..", "..", "target", "dl")
	entries, err := os.ReadDir(srcDir)
	if err != nil {
		return 0
	}
	if err := os.MkdirAll(dstDir, 0o755); err != nil {
		t.Fatal(err)
	}
	copied := 0
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		matched := false
		for _, p := range prefixes {
			if strings.HasPrefix(e.Name(), p) {
				matched = true
				break
			}
		}
		if !matched {
			continue
		}
		in, err := os.Open(filepath.Join(srcDir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		out, err := os.Create(filepath.Join(dstDir, e.Name()))
		if err != nil {
			in.Close()
			t.Fatal(err)
		}
		if _, err := io.Copy(out, in); err != nil {
			out.Close()
			in.Close()
			t.Fatal(err)
		}
		if err := out.Close(); err != nil {
			in.Close()
			t.Fatal(err)
		}
		in.Close()
		copied++
	}
	return copied
}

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
	if n := copyMatchingTarballs(t, filepath.Join(targetDir, "dl"), "bash-", "zlib-"); n < 2 {
		t.Skip("target/dl tarballs not present")
	}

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
			License  *struct {
				Expression string `json:"expression"`
				Method     string `json:"method"`
				Files      []struct {
					Path string `json:"path"`
					Hash string `json:"hash"`
				} `json:"files"`
			} `json:"license"`
		} `json:"packages"`
	}
	data, err := os.ReadFile(filepath.Join(bundleDir, "metadata.json"))
	if err != nil {
		t.Fatalf("read metadata: %v", err)
	}
	if err := json.Unmarshal(data, &meta); err != nil {
		t.Fatalf("parse metadata: %v", err)
	}
	if meta.SchemaVersion != 2 {
		t.Fatalf("metadata schema_version = %d, want 2", meta.SchemaVersion)
	}
	if len(meta.Packages) != 2 {
		t.Fatalf("metadata has %d packages, want 2", len(meta.Packages))
	}
	for _, p := range meta.Packages {
		if p.Filename == "" || p.URL == "" || p.Hash == "" {
			t.Errorf("metadata entry incomplete: %+v", p)
		}
		if p.License == nil || p.License.Expression == "" || len(p.License.Files) == 0 {
			t.Errorf("metadata license incomplete: %+v", p.License)
			continue
		}
		if _, err := os.Stat(filepath.Join(bundleDir, p.Filename)); err != nil {
			t.Errorf("tarball missing in bundle: %s", err)
		}
		for _, f := range p.License.Files {
			if _, err := os.Stat(filepath.Join(bundleDir, filepath.FromSlash(f.Path))); err != nil {
				t.Errorf("license file missing in bundle: %s", err)
			}
		}
		t.Logf("bundle: %s %s %s license=%s", p.Name, p.Version, p.Filename, p.License.Expression)
	}
	if _, err := os.Stat(filepath.Join(bundleDir, "sbom.spdx.json")); err != nil {
		t.Errorf("source bundle sbom missing: %s", err)
	}

	dlTarget := t.TempDir()
	dlDir := filepath.Join(dlTarget, "dl")
	if err := os.MkdirAll(dlDir, 0o755); err != nil {
		t.Fatal(err)
	}
	sm2, err := source.NewSourceManager(dlTarget, prebuilts, source.WithBundle(bundleDir))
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
	if pkg.Component.Expression == "" {
		t.Fatalf("bundle source package has no license: %+v", pkg.Component)
	}

	if _, err := sm2.Fetch("glibc"); err == nil {
		t.Fatalf("bundle Fetch of absent package should fail")
	}
	t.Log("bundle round trip OK")
}
