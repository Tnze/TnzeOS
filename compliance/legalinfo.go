package compliance

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/license"
	"github.com/Tnze/TnzeOS/sbom"
)

// ArtifactKindPkg optionally declares the artifact kind recorded in its SBOM
// manifest, for example "bootstrap" or "filesystem-image".
type ArtifactKindPkg interface {
	ArtifactKind() string
}

// LegalSidecarPkg marks a root artifact whose output directory should also
// receive a copy of sbom.spdx.json and licenses/ next to the artifact files.
type LegalSidecarPkg interface {
	LegalSidecar() bool
}

// ExportLegalInfo writes the SBOM and license materials for pkg under
// ${TARGET}/legal/<name>-<version>-<fullDigest>. outputPath must be the host
// package output directory as returned by executor.OutputPath.
func (a *Analyzer) ExportLegalInfo(pkg build.Pkg, outputPath string) (string, error) {
	if a == nil || a.cache == nil {
		return "", errors.New("compliance: analyzer is not initialized")
	}
	if a.targetDir == "" {
		return "", errors.New("compliance: empty target directory")
	}
	info, err := a.PackageInfo(pkg)
	if err != nil {
		return "", err
	}
	key, digest, err := legalArtifactKey(info, outputPath)
	if err != nil {
		return "", err
	}

	legalRoot := filepath.Join(a.targetDir, "legal")
	if err := os.MkdirAll(legalRoot, 0o755); err != nil {
		return "", fmt.Errorf("create legal-info directory: %w", err)
	}
	tmpDir, err := os.MkdirTemp(legalRoot, ".tmp-*")
	if err != nil {
		return "", fmt.Errorf("create temporary legal-info directory: %w", err)
	}
	keep := false
	defer func() {
		if !keep {
			os.RemoveAll(tmpDir)
		}
	}()
	if err := os.Chmod(tmpDir, 0o755); err != nil {
		return "", fmt.Errorf("set legal-info directory mode: %w", err)
	}
	licensesDir := filepath.Join(tmpDir, "licenses")
	if err := os.MkdirAll(licensesDir, 0o755); err != nil {
		return "", fmt.Errorf("create legal-info licenses directory: %w", err)
	}

	components := make([]sbom.Component, 0, len(info.Components))
	extracted := make(map[string]sbom.ExtractedLicense)
	for _, c := range info.Components {
		materials, err := a.componentMaterials(c)
		if err != nil {
			return "", fmt.Errorf("legal info for %s-%s: component %s: %w", info.Name, info.Version, componentLabel(c), err)
		}
		components = append(components, sbom.FromLicenseComponent(c))
		for _, lic := range extractedLicensesFromMaterials(c.Expression, materials) {
			if _, ok := extracted[lic.ID]; !ok {
				extracted[lic.ID] = lic
			}
		}
		if err := writeComponentLicenses(licensesDir, c, materials); err != nil {
			return "", fmt.Errorf("legal info for %s-%s: component %s: %w", info.Name, info.Version, componentLabel(c), err)
		}
	}

	extractedList := make([]sbom.ExtractedLicense, 0, len(extracted))
	for _, lic := range extracted {
		extractedList = append(extractedList, lic)
	}
	slices.SortFunc(extractedList, func(a, b sbom.ExtractedLicense) int {
		return strings.Compare(a.ID, b.ID)
	})

	manifest := &sbom.Manifest{
		SchemaVersion: sbom.SchemaVersion,
		Artifact: sbom.Artifact{
			Name:    info.Name,
			Version: info.Version,
			Kind:    artifactKind(pkg),
			Digest:  digest,
		},
		Components:        components,
		ExtractedLicenses: extractedList,
	}
	var buf bytes.Buffer
	if err := sbom.WriteSPDX23JSON(&buf, manifest); err != nil {
		return "", fmt.Errorf("write legal-info SBOM: %w", err)
	}
	if err := os.WriteFile(filepath.Join(tmpDir, "sbom.spdx.json"), buf.Bytes(), 0o644); err != nil {
		return "", fmt.Errorf("write legal-info SBOM: %w", err)
	}

	finalDir := filepath.Join(legalRoot, key)
	if err := os.RemoveAll(finalDir); err != nil {
		return "", fmt.Errorf("replace legal-info directory: %w", err)
	}
	if err := os.Rename(tmpDir, finalDir); err != nil {
		return "", fmt.Errorf("install legal-info directory: %w", err)
	}
	keep = true
	return finalDir, nil
}

// InstallLegalSidecar copies sbom.spdx.json and licenses/ from legalDir into
// artifactDir, next to the artifact files. Existing sidecar files are replaced
// while unrelated artifact files are preserved.
func InstallLegalSidecar(legalDir, artifactDir string) error {
	if err := requireDir(legalDir, "legal-info"); err != nil {
		return err
	}
	if err := requireDir(artifactDir, "artifact output"); err != nil {
		return err
	}
	sbomData, err := os.ReadFile(filepath.Join(legalDir, "sbom.spdx.json"))
	if err != nil {
		return fmt.Errorf("read legal-info SBOM: %w", err)
	}
	sourceLicenses := filepath.Join(legalDir, "licenses")
	if err := requireDir(sourceLicenses, "legal-info licenses"); err != nil {
		return err
	}

	tmpLicenses, err := os.MkdirTemp(artifactDir, ".licenses-*")
	if err != nil {
		return fmt.Errorf("create temporary sidecar licenses directory: %w", err)
	}
	keep := false
	defer func() {
		if !keep {
			os.RemoveAll(tmpLicenses)
		}
	}()
	if err := os.Chmod(tmpLicenses, 0o755); err != nil {
		return fmt.Errorf("set sidecar licenses directory mode: %w", err)
	}
	if err := copyTree(sourceLicenses, tmpLicenses); err != nil {
		return fmt.Errorf("copy legal-info licenses: %w", err)
	}

	if err := writeFileAtomic(filepath.Join(artifactDir, "sbom.spdx.json"), sbomData); err != nil {
		return fmt.Errorf("write sidecar SBOM: %w", err)
	}
	dstLicenses := filepath.Join(artifactDir, "licenses")
	if err := os.RemoveAll(dstLicenses); err != nil {
		return fmt.Errorf("replace sidecar licenses directory: %w", err)
	}
	if err := os.Rename(tmpLicenses, dstLicenses); err != nil {
		return fmt.Errorf("install sidecar licenses directory: %w", err)
	}
	keep = true
	return nil
}

func legalArtifactKey(info *PackageInfo, outputPath string) (key, digest string, err error) {
	if outputPath == "" {
		return "", "", fmt.Errorf("artifact %s-%s: empty output path", info.Name, info.Version)
	}
	key = filepath.Base(filepath.Clean(outputPath))
	if len(key) < 66 {
		return "", "", fmt.Errorf("artifact %s-%s: output path %q has no full digest", info.Name, info.Version, outputPath)
	}
	sep := len(key) - 65
	if key[sep] != '-' {
		return "", "", fmt.Errorf("artifact %s-%s: output path %q has no full digest", info.Name, info.Version, outputPath)
	}
	digest = key[len(key)-64:]
	if !isLowerHex(digest) {
		return "", "", fmt.Errorf("artifact %s-%s: output path %q has invalid full digest", info.Name, info.Version, outputPath)
	}
	if want := info.Name + "-" + info.Version + "-" + digest; key != want {
		return "", "", fmt.Errorf("artifact %s-%s: output directory %q does not match package identity", info.Name, info.Version, key)
	}
	return key, digest, nil
}

func isLowerHex(s string) bool {
	for i := range len(s) {
		c := s[i]
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

func artifactKind(pkg build.Pkg) string {
	pkg = normalizePkg(pkg)
	if kp, ok := pkg.(ArtifactKindPkg); ok {
		if kind := strings.TrimSpace(kp.ArtifactKind()); kind != "" {
			return kind
		}
	}
	return "artifact"
}

func (a *Analyzer) componentMaterials(c license.Component) ([]license.MaterialFile, error) {
	if c.Source.SHA3 == "" {
		if c.Name == "tnzeos" {
			material := license.ProjectLicenseMaterial()
			for _, f := range c.Files {
				if f.SHA3 != material.SHA3 {
					return nil, fmt.Errorf("project license file %s hash %s does not match embedded license", f.SourcePath, f.SHA3)
				}
			}
			return []license.MaterialFile{material}, nil
		}
		if len(c.Files) == 0 {
			return nil, nil
		}
		return nil, errors.New("license files have no source archive or known project material")
	}
	if len(c.Files) == 0 {
		return nil, nil
	}
	det, ok, err := a.cache.Load(c.Source.SHA3)
	if err != nil {
		return nil, fmt.Errorf("load license cache: %w", err)
	}
	if !ok {
		return nil, fmt.Errorf("license cache entry %s not found", c.Source.SHA3)
	}
	byPath := make(map[string]license.MaterialFile, len(det.Files))
	for _, f := range det.Files {
		byPath[f.SourcePath] = f
	}
	out := make([]license.MaterialFile, 0, len(c.Files))
	for _, f := range c.Files {
		rel, err := license.SafeRelativePath(f.SourcePath)
		if err != nil {
			return nil, err
		}
		mf, ok := byPath[rel]
		if !ok {
			return nil, fmt.Errorf("license file %s missing from cache entry %s", rel, c.Source.SHA3)
		}
		if mf.SHA3 != f.SHA3 {
			return nil, fmt.Errorf("license file %s hash mismatch: component %s, cache %s", rel, f.SHA3, mf.SHA3)
		}
		out = append(out, mf)
	}
	return out, nil
}

func writeComponentLicenses(licensesDir string, c license.Component, materials []license.MaterialFile) error {
	if len(materials) == 0 {
		return nil
	}
	dirName := componentDirName(c)
	for _, mf := range materials {
		rel, err := license.SafeRelativePath(mf.SourcePath)
		if err != nil {
			return err
		}
		dst := filepath.Join(licensesDir, dirName, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return fmt.Errorf("create license file directory: %w", err)
		}
		if err := os.WriteFile(dst, mf.Data, 0o644); err != nil {
			return fmt.Errorf("write license file %s: %w", mf.SourcePath, err)
		}
	}
	return nil
}

func componentDirName(c license.Component) string {
	name := sbom.CleanID(c.Name)
	if version := strings.TrimSpace(c.Version); version != "" {
		return name + "-" + sbom.CleanID(version)
	}
	return name
}

func extractedLicensesFromMaterials(expression string, materials []license.MaterialFile) []sbom.ExtractedLicense {
	refs := sbom.LicenseRefs(expression)
	if len(refs) == 0 {
		return nil
	}
	out := make([]sbom.ExtractedLicense, 0, len(refs))
	for _, ref := range refs {
		suffix := strings.TrimPrefix(ref, "LicenseRef-")
		if suffix == "" {
			continue
		}
		for _, mf := range materials {
			if strings.HasPrefix(mf.SHA3, suffix) {
				out = append(out, sbom.ExtractedLicense{
					ID:   ref,
					Name: path.Base(mf.SourcePath),
					Text: string(mf.Data),
				})
				break
			}
		}
	}
	return out
}

func requireDir(dir, what string) error {
	info, err := os.Stat(dir)
	if err != nil {
		return fmt.Errorf("%s directory %s: %w", what, dir, err)
	}
	if !info.IsDir() {
		return fmt.Errorf("%s path %s is not a directory", what, dir)
	}
	return nil
}

func copyTree(src, dst string) error {
	return filepath.WalkDir(src, func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, name)
		if err != nil {
			return err
		}
		out := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(out, 0o755)
		}
		if !d.Type().IsRegular() {
			return fmt.Errorf("unexpected non-regular file %s", name)
		}
		data, err := os.ReadFile(name)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		return os.WriteFile(out, data, 0o644)
	})
}
