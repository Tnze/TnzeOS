package source_test

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/build/source"
	"github.com/Tnze/TnzeOS/license"
)

type testHostPkg struct {
	name string
}

func (p testHostPkg) Name() string                      { return p.name }
func (p testHostPkg) Version() string                   { return "1" }
func (p testHostPkg) Category() build.PkgCategory       { return build.CategoryDefault }
func (p testHostPkg) Evaluate(build.BuildContext) error { return nil }

var testHostPkgs = build.SimpleProvider{
	testHostPkg{"tar"}, testHostPkg{"gzip"}, testHostPkg{"xz"},
	testHostPkg{"bzip2"}, testHostPkg{"zstd"}, testHostPkg{"clzip"},
}

const testMIT = `MIT License

Copyright (c) 2024 Demo Authors

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
`

func makeTarball(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for name, content := range files {
		if err := tw.WriteHeader(&tar.Header{
			Name: "demo-1.0/" + name,
			Mode: 0o644,
			Size: int64(len(content)),
		}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func setupDemoIndex(t *testing.T, tarball []byte) (targetDir, indexFile string) {
	t.Helper()
	targetDir = t.TempDir()
	dlDir := filepath.Join(targetDir, "dl")
	if err := os.MkdirAll(dlDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dlDir, "demo-1.0.tar.gz"), tarball, 0o644); err != nil {
		t.Fatal(err)
	}
	indexFile = filepath.Join(targetDir, "index.json")
	idx := `{
		"schema_version": 1,
		"generated": "2026-01-01T00:00:00Z",
		"packages": [{
			"name": "demo",
			"versions": [{"version": "1.0", "url": "https://example.invalid/demo-1.0.tar.gz"}]
		}]
	}`
	if err := os.WriteFile(indexFile, []byte(idx), 0o644); err != nil {
		t.Fatal(err)
	}
	return targetDir, indexFile
}

func TestLicenseBundleRoundTrip(t *testing.T) {
	tarball := makeTarball(t, map[string]string{
		"LICENSE": testMIT,
		"main.c":  "int main(void) { return 0; }\n",
	})
	targetDir, indexFile := setupDemoIndex(t, tarball)

	sm, err := source.NewSourceManager(targetDir, testHostPkgs, source.WithIndex(indexFile))
	if err != nil {
		t.Fatalf("NewSourceManager: %v", err)
	}
	pkg, err := sm.Fetch("demo")
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	bundleDir := filepath.Join(t.TempDir(), "bundle")
	if err := sm.GenerateBundle(context.Background(), bundleDir); err != nil {
		t.Fatalf("GenerateBundle: %v", err)
	}
	if err := sm.Download(context.Background()); err != nil {
		t.Fatalf("Download: %v", err)
	}

	var meta struct {
		SchemaVersion int `json:"schema_version"`
		Packages      []struct {
			Name    string `json:"name"`
			Version string `json:"version"`
			Hash    string `json:"hash"`
			License struct {
				Expression string `json:"expression"`
				Method     string `json:"method"`
				Files      []struct {
					Path       string `json:"path"`
					SourcePath string `json:"source_path"`
					Hash       string `json:"hash"`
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
		t.Fatalf("schema_version = %d, want 2", meta.SchemaVersion)
	}
	if len(meta.Packages) != 1 {
		t.Fatalf("packages = %d", len(meta.Packages))
	}
	p := meta.Packages[0]
	if p.Name != "demo" || p.License.Expression != "MIT" {
		t.Fatalf("unexpected package license record: %+v", p)
	}
	if len(p.License.Files) != 1 || p.License.Files[0].SourcePath != "LICENSE" {
		t.Fatalf("unexpected license files: %+v", p.License.Files)
	}
	licPath := filepath.Join(bundleDir, filepath.FromSlash(p.License.Files[0].Path))
	licData, err := os.ReadFile(licPath)
	if err != nil {
		t.Fatalf("read bundle license file: %v", err)
	}
	if string(licData) != testMIT {
		t.Fatal("bundle license file content mismatch")
	}
	if got := license.HashBytes(licData); got != p.License.Files[0].Hash {
		t.Fatalf("license file hash mismatch: %s vs %s", got, p.License.Files[0].Hash)
	}
	if _, err := os.Stat(filepath.Join(bundleDir, "sbom.spdx.json")); err != nil {
		t.Fatalf("source bundle sbom missing: %v", err)
	}
	if pkg.Component.Expression != "MIT" {
		t.Fatalf("source pkg component = %+v", pkg.Component)
	}

	// Consume the generated bundle in a clean target directory.
	target2 := t.TempDir()
	sm2, err := source.NewSourceManager(target2, testHostPkgs, source.WithBundle(bundleDir))
	if err != nil {
		t.Fatalf("NewSourceManager bundle: %v", err)
	}
	pkg2, err := sm2.Fetch("demo")
	if err != nil {
		t.Fatalf("bundle Fetch: %v", err)
	}
	if err := sm2.Download(context.Background()); err != nil {
		t.Fatalf("bundle Download: %v", err)
	}
	if pkg2.Component.Expression != "MIT" || pkg2.Component.Method != license.MethodLicenseFile {
		t.Fatalf("bundle component = %+v", pkg2.Component)
	}
	if _, err := os.Stat(filepath.Join(target2, "meta", "licenses", p.Hash, "evidence.json")); err != nil {
		t.Fatalf("license cache not populated: %v", err)
	}

	// Tampering with a bundle license file must be detected.
	if err := os.WriteFile(licPath, []byte("tampered"), 0o644); err != nil {
		t.Fatal(err)
	}
	target3 := t.TempDir()
	sm3, err := source.NewSourceManager(target3, testHostPkgs, source.WithBundle(bundleDir))
	if err != nil {
		t.Fatalf("NewSourceManager tampered bundle: %v", err)
	}
	if _, err := sm3.Fetch("demo"); err != nil {
		t.Fatalf("tampered Fetch: %v", err)
	}
	if err := sm3.Download(context.Background()); err == nil {
		t.Fatal("expected Download to fail on tampered bundle license file")
	}
}

func TestIndexDownloadResolvesLicense(t *testing.T) {
	tarball := makeTarball(t, map[string]string{"LICENSE": testMIT})
	targetDir, indexFile := setupDemoIndex(t, tarball)
	sm, err := source.NewSourceManager(targetDir, testHostPkgs, source.WithIndex(indexFile))
	if err != nil {
		t.Fatal(err)
	}
	pkg, err := sm.Fetch("demo")
	if err != nil {
		t.Fatal(err)
	}
	if err := sm.Download(context.Background()); err != nil {
		t.Fatalf("Download: %v", err)
	}
	if pkg.Component.Expression != "MIT" {
		t.Fatalf("component = %+v", pkg.Component)
	}
	if comps := pkg.Components(); len(comps) != 1 || comps[0].Expression != "MIT" {
		t.Fatalf("Components() = %+v", pkg.Components())
	}
}

func TestSourceBundleSBOBCustomLicense(t *testing.T) {
	custom := "Demo Proprietary License\nYou may only use this software for internal testing.\n"
	tarball := makeTarball(t, map[string]string{"LICENSE": custom})
	targetDir, indexFile := setupDemoIndex(t, tarball)
	sm, err := source.NewSourceManager(targetDir, testHostPkgs, source.WithIndex(indexFile))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sm.Fetch("demo"); err != nil {
		t.Fatal(err)
	}
	bundleDir := filepath.Join(t.TempDir(), "bundle")
	if err := sm.GenerateBundle(context.Background(), bundleDir); err != nil {
		t.Fatalf("GenerateBundle: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(bundleDir, "sbom.spdx.json"))
	if err != nil {
		fatal := err
		t.Fatalf("read sbom: %v", fatal)
	}
	var doc struct {
		CreationInfo struct {
			Created string `json:"created"`
		} `json:"creationInfo"`
		Packages []struct {
			LicenseConcluded string `json:"licenseConcluded"`
		} `json:"packages"`
		HasExtractedLicensingInfos []struct {
			LicenseID     string `json:"licenseId"`
			ExtractedText string `json:"extractedText"`
		} `json:"hasExtractedLicensingInfos"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatalf("parse sbom: %v", err)
	}
	if doc.CreationInfo.Created != "1970-01-01T00:00:00Z" {
		t.Fatalf("created = %q", doc.CreationInfo.Created)
	}
	if len(doc.HasExtractedLicensingInfos) != 1 || doc.HasExtractedLicensingInfos[0].ExtractedText != custom {
		t.Fatalf("extracted licenses = %+v", doc.HasExtractedLicensingInfos)
	}
}

func TestGenerateBundleRejectsUnresolvedLicense(t *testing.T) {
	tarball := makeTarball(t, map[string]string{"main.c": "int main(void) { return 0; }\n"})
	targetDir, indexFile := setupDemoIndex(t, tarball)
	sm, err := source.NewSourceManager(targetDir, testHostPkgs, source.WithIndex(indexFile))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sm.Fetch("demo"); err != nil {
		t.Fatal(err)
	}
	err = sm.GenerateBundle(context.Background(), filepath.Join(t.TempDir(), "bundle"))
	if err == nil || !strings.Contains(err.Error(), "unresolved license") {
		t.Fatalf("GenerateBundle error = %v, want unresolved license", err)
	}
}

func TestGenerateBundleAppliesLicenseHint(t *testing.T) {
	tarball := makeTarball(t, map[string]string{"LICENSE": "Demo Proprietary License\nAll rights reserved.\n"})
	targetDir, indexFile := setupDemoIndex(t, tarball)
	sm, err := source.NewSourceManager(targetDir, testHostPkgs, source.WithIndex(indexFile))
	if err != nil {
		t.Fatal(err)
	}
	pkg, err := sm.Fetch("demo")
	if err != nil {
		t.Fatal(err)
	}
	pkg.SetLicenseHint("MIT", "demo package overrides custom license")
	bundleDir := filepath.Join(t.TempDir(), "bundle")
	if err := sm.GenerateBundle(context.Background(), bundleDir); err != nil {
		t.Fatalf("GenerateBundle: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(bundleDir, "metadata.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"expression": "MIT"`) || !strings.Contains(string(data), `"method": "override"`) {
		t.Fatalf("metadata does not contain override license:\n%s", data)
	}
	if !strings.Contains(string(data), `"reason": "demo package overrides custom license"`) {
		t.Fatalf("metadata does not contain override reason:\n%s", data)
	}
}
