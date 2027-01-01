package compliance

import (
	"encoding/hex"
	"fmt"
	"log/slog"
	"path/filepath"

	"github.com/Tnze/TnzeOS/license"
	pkgsource "github.com/Tnze/TnzeOS/pkgs/source"
)

func (a *Analyzer) ensureSourceComponent(src *pkgsource.SourcePkg) error {
	if a.sourceResolved[src] {
		return nil
	}
	hint, err := src.LicenseHint()
	if err != nil {
		return err
	}

	filename := filepath.Base(src.Path)
	tarball := filepath.Join(a.targetDir, filepath.FromSlash(src.Path))
	hash := hex.EncodeToString(src.Hash[:])
	if src.Hash == ([32]byte{}) {
		hash, err = license.HashFile(tarball)
		if err != nil {
			return fmt.Errorf("hash source tarball: %w", err)
		}
	}

	var det *license.Detection
	url := a.sourceURL(src.PkgName, src.PkgVersion)
	if a.bundleMeta != nil {
		if p := findBundlePackage(a.bundleMeta, src.PkgName, src.PkgVersion); p != nil && p.License != nil {
			d, err := detectionFromBundleLicense(a.bundleDir, p.License)
			if err != nil {
				return err
			}
			if hint != nil {
				hintExpr := license.NormalizeExpression(hint.Expression)
				if d.Expression != "" {
					if hintExpr != license.NormalizeExpression(d.Expression) {
						return fmt.Errorf("license hint %q conflicts with bundle metadata %q", hintExpr, d.Expression)
					}
				} else {
					d, err = license.ApplyHint(d, hint)
					if err != nil {
						return err
					}
				}
			}
			det = d
		}
	}

	if det == nil {
		d, ok, err := a.cache.Load(hash)
		if err != nil {
			return fmt.Errorf("license cache: %w", err)
		}
		if ok {
			det, err = license.ApplyHint(d, hint)
			if err != nil {
				return err
			}
		} else {
			d, err := license.DetectTarball(tarball)
			if err != nil {
				return fmt.Errorf("detect license: %w", err)
			}
			det, err = license.ApplyHint(d, hint)
			if err != nil {
				return err
			}
		}
	}

	if err := a.cache.Save(hash, det); err != nil {
		slog.Warn("Failed to cache license evidence", "package", src.Name(), "err", err)
	}

	src.Component = license.ComponentFromDetection(src.PkgName, src.PkgVersion, license.SourceRef{
		Filename: filename,
		URL:      url,
		SHA3:     hash,
	}, det)
	a.sourceResolved[src] = true
	return nil
}

func (a *Analyzer) sourceURL(name, version string) string {
	if p := findBundlePackage(a.bundleMeta, name, version); p != nil {
		return p.URL
	}
	if a.index != nil {
		if pkg, ok := a.index.Package(name); ok {
			if v, ok := pkg.Version(version); ok {
				return v.URL
			}
		}
	}
	return ""
}
