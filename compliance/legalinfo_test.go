package compliance

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/index"
	"github.com/Tnze/TnzeOS/license"
	pkgsource "github.com/Tnze/TnzeOS/pkgs/source"
)

type testSPDXDocument struct {
	SPDXVersion  string `json:"spdxVersion"`
	CreationInfo struct {
		Created string `json:"created"`
	} `json:"creationInfo"`
	Packages []struct {
		Name             string `json:"name"`
		VersionInfo      string `json:"versionInfo"`
		DownloadLocation string `json:"downloadLocation"`
		LicenseConcluded string `json:"licenseConcluded"`
	} `json:"packages"`
	HasExtractedLicensingInfos []struct {
		LicenseID     string `json:"licenseId"`
		Name          string `json:"name"`
		ExtractedText string `json:"extractedText"`
	} `json:"hasExtractedLicensingInfos"`
}

func writeLegalTestSource(t *testing.T, targetDir string, files map[string]string) *pkgsource.SourcePkg {
	t.Helper()
	tarball := makeTarball(t, files)
	path := filepath.Join(targetDir, "dl", "demo-1.0.tar.gz")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, tarball, 0o644); err != nil {
		t.Fatal(err)
	}
	return &pkgsource.SourcePkg{
		PkgName:    "demo",
		PkgVersion: "1.0",
		Path:       "dl/demo-1.0.tar.gz",
		Tar:        &fakePkg{name: "tar", version: "1"},
		GZip:       &fakePkg{name: "gzip", version: "1"},
	}
}

func writeLegalTestOutput(t *testing.T, targetDir, name, version, digest string) string {
	t.Helper()
	outDir := filepath.Join(targetDir, "out", name+"-"+version+"-"+digest)
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(outDir, "artifact.bin"), []byte("artifact"), 0o644); err != nil {
		t.Fatal(err)
	}
	return outDir
}

func readTestSPDX(t *testing.T, filename string) testSPDXDocument {
	t.Helper()
	data, err := os.ReadFile(filename)
	if err != nil {
		t.Fatal(err)
	}
	var doc testSPDXDocument
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatalf("parse %s: %v", filename, err)
	}
	return doc
}

func TestExportLegalInfo(t *testing.T) {
	targetDir := t.TempDir()
	src := writeLegalTestSource(t, targetDir, map[string]string{
		"LICENSE": testMIT,
		"main.c":  "int main(void) { return 0; }\n",
	})
	root := &fakePkg{
		name: "demo", version: "1",
		components: []license.Component{license.ProjectComponent()},
		eval: func(ctx build.BuildContext) error {
			_, err := ctx.InputPkg(src, "source")
			return err
		},
	}
	idx := index.Index{
		SchemaVersion: index.SchemaVersion,
		Packages: []index.IndexPackage{{
			Name: "demo",
			Versions: []index.IndexVersion{{
				Version: "1.0",
				URL:     "https://example.invalid/demo-1.0.tar.gz",
			}},
		}},
	}
	indexDir := t.TempDir()
	if err := idx.Save(indexDir); err != nil {
		t.Fatal(err)
	}
	analyzer, err := NewAnalyzer(Options{
		TargetDir: targetDir,
		IndexFile: filepath.Join(indexDir, index.FileName),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := analyzer.Validate(root); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	const digest = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	outDir := writeLegalTestOutput(t, targetDir, "demo", "1", digest)

	legalDir, err := analyzer.ExportLegalInfo(root, outDir)
	if err != nil {
		t.Fatalf("ExportLegalInfo: %v", err)
	}
	wantLegalDir := filepath.Join(targetDir, "legal", "demo-1-"+digest)
	if legalDir != wantLegalDir {
		t.Fatalf("legal dir = %q, want %q", legalDir, wantLegalDir)
	}

	sbomPath := filepath.Join(legalDir, "sbom.spdx.json")
	doc := readTestSPDX(t, sbomPath)
	if doc.SPDXVersion != "SPDX-2.3" || doc.CreationInfo.Created != "1970-01-01T00:00:00Z" {
		t.Fatalf("unexpected SPDX header: %+v", doc)
	}
	if len(doc.Packages) != 3 {
		t.Fatalf("packages = %+v, want artifact + 2 components", doc.Packages)
	}
	if doc.Packages[0].Name != "demo" || doc.Packages[0].LicenseConcluded != "NOASSERTION" {
		t.Fatalf("artifact package = %+v", doc.Packages[0])
	}
	if doc.Packages[1].Name != "demo" || doc.Packages[1].VersionInfo != "1.0" || doc.Packages[1].LicenseConcluded != "MIT" {
		t.Fatalf("source component package = %+v", doc.Packages[1])
	}
	if doc.Packages[1].DownloadLocation != "https://example.invalid/demo-1.0.tar.gz" {
		t.Fatalf("source downloadLocation = %q", doc.Packages[1].DownloadLocation)
	}
	if doc.Packages[2].Name != "tnzeos" || doc.Packages[2].LicenseConcluded != "Apache-2.0" {
		t.Fatalf("project component package = %+v", doc.Packages[2])
	}

	gotSourceLicense, err := os.ReadFile(filepath.Join(legalDir, "licenses", "demo-1.0", "LICENSE"))
	if err != nil {
		t.Fatalf("read source license: %v", err)
	}
	if string(gotSourceLicense) != testMIT {
		t.Fatal("source license content mismatch")
	}
	projectData, err := os.ReadFile(filepath.Join(legalDir, "licenses", "tnzeos", "LICENSE"))
	if err != nil {
		t.Fatalf("read project license: %v", err)
	}
	if !bytes.Equal(projectData, license.ProjectLicenseMaterial().Data) {
		t.Fatal("project license content mismatch")
	}

	// Legal info must not be written into the package output directory.
	entries, err := os.ReadDir(outDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "artifact.bin" {
		t.Fatalf("ordinary output directory was modified: %v", entries)
	}

	// Re-export replaces the directory deterministically and removes stale files.
	stale := filepath.Join(legalDir, "licenses", "stale")
	if err := os.WriteFile(stale, []byte("stale"), 0o644); err != nil {
		t.Fatal(err)
	}
	legalDir2, err := analyzer.ExportLegalInfo(root, outDir)
	if err != nil {
		t.Fatalf("second ExportLegalInfo: %v", err)
	}
	if legalDir2 != legalDir {
		t.Fatalf("second legal dir = %q, want %q", legalDir2, legalDir)
	}
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Fatalf("stale file survived re-export: %v", err)
	}
}

func TestExportLegalInfoCustomLicenseRef(t *testing.T) {
	targetDir := t.TempDir()
	custom := "Demo Proprietary License\nYou may only use this software for internal testing.\n"
	src := writeLegalTestSource(t, targetDir, map[string]string{"LICENSE": custom})
	root := &fakePkg{
		name: "app", version: "1",
		components: []license.Component{},
		eval: func(ctx build.BuildContext) error {
			_, err := ctx.InputPkg(src, "source")
			return err
		},
	}
	analyzer, err := NewAnalyzer(Options{TargetDir: targetDir})
	if err != nil {
		t.Fatal(err)
	}
	if err := analyzer.Validate(root); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	const digest = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	outDir := writeLegalTestOutput(t, targetDir, "app", "1", digest)

	legalDir, err := analyzer.ExportLegalInfo(root, outDir)
	if err != nil {
		t.Fatalf("ExportLegalInfo: %v", err)
	}
	doc := readTestSPDX(t, filepath.Join(legalDir, "sbom.spdx.json"))
	if len(doc.Packages) != 2 {
		t.Fatalf("packages = %+v, want artifact + source component", doc.Packages)
	}
	expr := doc.Packages[1].LicenseConcluded
	if !strings.HasPrefix(expr, "LicenseRef-") {
		t.Fatalf("licenseConcluded = %q, want LicenseRef-*", expr)
	}
	if len(doc.HasExtractedLicensingInfos) != 1 {
		t.Fatalf("extracted licenses = %+v", doc.HasExtractedLicensingInfos)
	}
	extracted := doc.HasExtractedLicensingInfos[0]
	if extracted.LicenseID != expr || extracted.ExtractedText != custom {
		t.Fatalf("extracted license = %+v", extracted)
	}
	got, err := os.ReadFile(filepath.Join(legalDir, "licenses", "demo-1.0", "LICENSE"))
	if err != nil {
		t.Fatalf("read copied custom license: %v", err)
	}
	if string(got) != custom {
		t.Fatal("custom license content mismatch")
	}
}

func TestInstallLegalSidecar(t *testing.T) {
	legalDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(legalDir, "sbom.spdx.json"), []byte(`{"ok":true}`), 0o644); err != nil {
		t.Fatal(err)
	}
	srcLicenseDir := filepath.Join(legalDir, "licenses", "demo-1.0")
	if err := os.MkdirAll(srcLicenseDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srcLicenseDir, "LICENSE"), []byte(testMIT), 0o644); err != nil {
		t.Fatal(err)
	}

	outDir := t.TempDir()
	tarballPath := filepath.Join(outDir, "bootstrap-arm64.tar.gz")
	tarballData := []byte("tarball bytes")
	if err := os.WriteFile(tarballPath, tarballData, 0o644); err != nil {
		t.Fatal(err)
	}
	staleDir := filepath.Join(outDir, "licenses", "stale")
	if err := os.MkdirAll(staleDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(staleDir, "OLD"), []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := InstallLegalSidecar(legalDir, outDir); err != nil {
		t.Fatalf("InstallLegalSidecar: %v", err)
	}
	gotTarball, err := os.ReadFile(tarballPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(gotTarball, tarballData) {
		t.Fatal("sidecar install modified the artifact file")
	}
	gotSBOM, err := os.ReadFile(filepath.Join(outDir, "sbom.spdx.json"))
	if err != nil {
		t.Fatal(err)
	}
	if string(gotSBOM) != `{"ok":true}` {
		t.Fatalf("sidecar SBOM = %q", gotSBOM)
	}
	gotLicense, err := os.ReadFile(filepath.Join(outDir, "licenses", "demo-1.0", "LICENSE"))
	if err != nil {
		t.Fatal(err)
	}
	if string(gotLicense) != testMIT {
		t.Fatal("sidecar license content mismatch")
	}
	if _, err := os.Stat(staleDir); !os.IsNotExist(err) {
		t.Fatalf("stale sidecar directory survived: %v", err)
	}
}

func TestExportLegalInfoRejectsOutputWithoutDigest(t *testing.T) {
	targetDir := t.TempDir()
	root := &fakePkg{
		name: "app", version: "1",
		components: []license.Component{license.ProjectComponent()},
	}
	analyzer, err := NewAnalyzer(Options{TargetDir: targetDir})
	if err != nil {
		t.Fatal(err)
	}
	if err := analyzer.Validate(root); err != nil {
		t.Fatal(err)
	}
	if _, err := analyzer.ExportLegalInfo(root, filepath.Join(targetDir, "out", "app-1")); err == nil {
		t.Fatal("expected error for output path without FullDigest")
	}
}
