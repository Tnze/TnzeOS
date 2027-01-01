package compliance

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/license"
	pkgsource "github.com/Tnze/TnzeOS/pkgs/source"
)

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

func writeBundleDir(t *testing.T, tarball []byte, withLicense bool) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "demo-1.0.tar.gz"), tarball, 0o644); err != nil {
		t.Fatal(err)
	}
	hash, err := license.HashFile(filepath.Join(dir, "demo-1.0.tar.gz"))
	if err != nil {
		t.Fatal(err)
	}
	meta := BundleMetadata{
		SchemaVersion: 1,
		Generated:     "2026-01-01T00:00:00Z",
		Packages: []BundlePackage{{
			Name:     "demo",
			Version:  "1.0",
			Filename: "demo-1.0.tar.gz",
			URL:      "https://example.invalid/demo-1.0.tar.gz",
			Hash:     hash,
		}},
	}
	if withLicense {
		meta.SchemaVersion = 2
		meta.Packages[0].License = &BundleLicense{Expression: "MIT", Method: license.MethodLicenseFile}
	}
	data, err := json.MarshalIndent(meta, "", "\t")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "metadata.json"), data, 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func copyFile(t *testing.T, src, dst string) {
	t.Helper()
	in, err := os.Open(src)
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		t.Fatal(err)
	}
	out, err := os.Create(dst)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		t.Fatal(err)
	}
	if err := out.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestEnrichBundle(t *testing.T) {
	tarball := makeTarball(t, map[string]string{
		"LICENSE": testMIT,
		"main.c":  "int main(void) { return 0; }\n",
	})
	dir := writeBundleDir(t, tarball, false)
	if err := EnrichBundle(dir, license.NewCache(t.TempDir()), nil); err != nil {
		t.Fatalf("EnrichBundle: %v", err)
	}

	meta, err := ReadBundleMetadata(dir)
	if err != nil {
		t.Fatal(err)
	}
	if meta.SchemaVersion != 2 || len(meta.Packages) != 1 {
		t.Fatalf("unexpected metadata: %+v", meta)
	}
	pkg := meta.Packages[0]
	if pkg.License == nil || pkg.License.Expression != "MIT" {
		t.Fatalf("unexpected license record: %+v", pkg.License)
	}
	if len(pkg.License.Files) != 1 || pkg.License.Files[0].SourcePath != "LICENSE" {
		t.Fatalf("unexpected license files: %+v", pkg.License.Files)
	}
	licPath := filepath.Join(dir, filepath.FromSlash(pkg.License.Files[0].Path))
	licData, err := os.ReadFile(licPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(licData) != testMIT {
		t.Fatal("bundle license content mismatch")
	}
	if got := license.HashBytes(licData); got != pkg.License.Files[0].Hash {
		t.Fatalf("license hash mismatch: %s vs %s", got, pkg.License.Files[0].Hash)
	}

	sbomData, err := os.ReadFile(filepath.Join(dir, "sbom.spdx.json"))
	if err != nil {
		t.Fatalf("read source bundle sbom: %v", err)
	}
	var doc struct {
		SPDXVersion  string `json:"spdxVersion"`
		CreationInfo struct {
			Created string `json:"created"`
		} `json:"creationInfo"`
		Packages []struct {
			Name             string `json:"name"`
			LicenseConcluded string `json:"licenseConcluded"`
		} `json:"packages"`
	}
	if err := json.Unmarshal(sbomData, &doc); err != nil {
		t.Fatal(err)
	}
	if doc.SPDXVersion != "SPDX-2.3" || doc.CreationInfo.Created != "1970-01-01T00:00:00Z" {
		t.Fatalf("unexpected sbom header: %+v", doc)
	}
}

func TestEnrichBundleRejectsUnresolvedLicense(t *testing.T) {
	tarball := makeTarball(t, map[string]string{"main.c": "int main(void) { return 0; }\n"})
	dir := writeBundleDir(t, tarball, false)
	err := EnrichBundle(dir, license.NewCache(t.TempDir()), nil)
	if err == nil || !strings.Contains(err.Error(), "unresolved license") {
		t.Fatalf("EnrichBundle error = %v", err)
	}
}

func TestEnrichBundleAppliesHint(t *testing.T) {
	tarball := makeTarball(t, map[string]string{"LICENSE": "Demo Proprietary License\nAll rights reserved.\n"})
	dir := writeBundleDir(t, tarball, false)
	hints := map[string]*license.Hint{
		HintKey("demo", "1.0"): {Expression: "MIT", Reason: "test override"},
	}
	if err := EnrichBundle(dir, license.NewCache(t.TempDir()), hints); err != nil {
		t.Fatalf("EnrichBundle: %v", err)
	}
	meta, err := ReadBundleMetadata(dir)
	if err != nil {
		t.Fatal(err)
	}
	lic := meta.Packages[0].License
	if lic == nil || lic.Expression != "MIT" || lic.Method != license.MethodOverride || lic.Reason != "test override" {
		t.Fatalf("unexpected license record: %+v", lic)
	}
}

func TestEnrichBundleCustomLicenseSBOM(t *testing.T) {
	custom := "Demo Proprietary License\nYou may only use this software for internal testing.\n"
	tarball := makeTarball(t, map[string]string{"LICENSE": custom})
	dir := writeBundleDir(t, tarball, false)
	if err := EnrichBundle(dir, license.NewCache(t.TempDir()), nil); err != nil {
		t.Fatalf("EnrichBundle: %v", err)
	}
	meta, err := ReadBundleMetadata(dir)
	if err != nil {
		t.Fatal(err)
	}
	lic := meta.Packages[0].License
	if lic == nil || !strings.HasPrefix(lic.Expression, "LicenseRef-") {
		t.Fatalf("unexpected license record: %+v", lic)
	}
	data, err := os.ReadFile(filepath.Join(dir, "sbom.spdx.json"))
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		HasExtractedLicensingInfos []struct {
			LicenseID     string `json:"licenseId"`
			ExtractedText string `json:"extractedText"`
		} `json:"hasExtractedLicensingInfos"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.HasExtractedLicensingInfos) != 1 || doc.HasExtractedLicensingInfos[0].ExtractedText != custom {
		t.Fatalf("extracted licenses = %+v", doc.HasExtractedLicensingInfos)
	}
}

func TestEnrichBundleHashMismatch(t *testing.T) {
	tarball := makeTarball(t, map[string]string{"LICENSE": testMIT})
	dir := writeBundleDir(t, tarball, false)
	meta, err := ReadBundleMetadata(dir)
	if err != nil {
		t.Fatal(err)
	}
	meta.Packages[0].Hash = strings.Repeat("0", 64)
	if err := writeBundleMetadata(dir, meta); err != nil {
		t.Fatal(err)
	}
	if err := EnrichBundle(dir, license.NewCache(t.TempDir()), nil); err == nil || !strings.Contains(err.Error(), "hash mismatch") {
		t.Fatalf("EnrichBundle error = %v", err)
	}
}

func newTestSourcePkg(targetDir, bundleDir string) *pkgsource.SourcePkg {
	// The tarball is copied into targetDir/dl to model Download.
	_ = targetDir
	_ = bundleDir
	return &pkgsource.SourcePkg{
		PkgName:    "demo",
		PkgVersion: "1.0",
		Path:       "dl/demo-1.0.tar.gz",
		Tar:        &fakePkg{name: "tar", version: "1"},
		GZip:       &fakePkg{name: "gzip", version: "1"},
	}
}

func TestAnalyzerResolvesSourceFromTarball(t *testing.T) {
	tarball := makeTarball(t, map[string]string{"LICENSE": testMIT})
	targetDir := t.TempDir()
	dlPath := filepath.Join(targetDir, "dl", "demo-1.0.tar.gz")
	if err := os.MkdirAll(filepath.Dir(dlPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dlPath, tarball, 0o644); err != nil {
		t.Fatal(err)
	}
	src := newTestSourcePkg(targetDir, "")
	root := &fakePkg{
		name: "app", version: "1.0",
		components: []license.Component{{Name: "app", Version: "1.0", Expression: "MIT"}},
		eval: func(ctx build.BuildContext) error {
			_, err := ctx.InputPkg(src, "source")
			return err
		},
	}
	a, err := NewAnalyzer(Options{TargetDir: targetDir})
	if err != nil {
		t.Fatal(err)
	}
	if err := a.Validate(root); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if src.Component.Expression != "MIT" || src.Component.Method != license.MethodLicenseFile {
		t.Fatalf("source component = %+v", src.Component)
	}
	hash, err := license.HashFile(dlPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(targetDir, "meta", "licenses", hash, "evidence.json")); err != nil {
		t.Fatalf("license cache not populated: %v", err)
	}
}

func TestAnalyzerConsumesBundleV2(t *testing.T) {
	tarball := makeTarball(t, map[string]string{"LICENSE": testMIT})
	bundleDir := writeBundleDir(t, tarball, false)
	if err := EnrichBundle(bundleDir, license.NewCache(t.TempDir()), nil); err != nil {
		t.Fatalf("EnrichBundle: %v", err)
	}

	targetDir := t.TempDir()
	dlPath := filepath.Join(targetDir, "dl", "demo-1.0.tar.gz")
	copyFile(t, filepath.Join(bundleDir, "demo-1.0.tar.gz"), dlPath)
	src := newTestSourcePkg(targetDir, bundleDir)
	root := &fakePkg{
		name: "app", version: "1.0",
		components: []license.Component{{Name: "app", Version: "1.0", Expression: "MIT"}},
		eval: func(ctx build.BuildContext) error {
			_, err := ctx.InputPkg(src, "source")
			return err
		},
	}
	a, err := NewAnalyzer(Options{TargetDir: targetDir, BundleDir: bundleDir})
	if err != nil {
		t.Fatal(err)
	}
	if err := a.Validate(root); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if src.Component.Expression != "MIT" || src.Component.Source.URL == "" {
		t.Fatalf("source component = %+v", src.Component)
	}

	// Tampered bundle license file must be rejected.
	meta, err := ReadBundleMetadata(bundleDir)
	if err != nil {
		t.Fatal(err)
	}
	licPath := filepath.Join(bundleDir, filepath.FromSlash(meta.Packages[0].License.Files[0].Path))
	if err := os.WriteFile(licPath, []byte("tampered"), 0o644); err != nil {
		t.Fatal(err)
	}
	targetDir2 := t.TempDir()
	copyFile(t, filepath.Join(bundleDir, "demo-1.0.tar.gz"), filepath.Join(targetDir2, "dl", "demo-1.0.tar.gz"))
	src2 := newTestSourcePkg(targetDir2, bundleDir)
	root2 := &fakePkg{
		name: "app2", version: "1.0",
		components: []license.Component{{Name: "app2", Version: "1.0", Expression: "MIT"}},
		eval: func(ctx build.BuildContext) error {
			_, err := ctx.InputPkg(src2, "source")
			return err
		},
	}
	a2, err := NewAnalyzer(Options{TargetDir: targetDir2, BundleDir: bundleDir})
	if err != nil {
		t.Fatal(err)
	}
	if err := a2.Validate(root2); err == nil || !strings.Contains(err.Error(), "hash mismatch") {
		t.Fatalf("tampered bundle error = %v", err)
	}
}

func TestAnalyzerConsumesBundleV1Fallback(t *testing.T) {
	tarball := makeTarball(t, map[string]string{"LICENSE": testMIT})
	bundleDir := writeBundleDir(t, tarball, false) // v1: no license field
	targetDir := t.TempDir()
	copyFile(t, filepath.Join(bundleDir, "demo-1.0.tar.gz"), filepath.Join(targetDir, "dl", "demo-1.0.tar.gz"))
	src := newTestSourcePkg(targetDir, bundleDir)
	root := &fakePkg{
		name: "app", version: "1.0",
		components: []license.Component{{Name: "app", Version: "1.0", Expression: "MIT"}},
		eval: func(ctx build.BuildContext) error {
			_, err := ctx.InputPkg(src, "source")
			return err
		},
	}
	a, err := NewAnalyzer(Options{TargetDir: targetDir, BundleDir: bundleDir})
	if err != nil {
		t.Fatal(err)
	}
	if err := a.Validate(root); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if src.Component.Expression != "MIT" {
		t.Fatalf("source component = %+v", src.Component)
	}
}
