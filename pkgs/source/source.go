package source

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/license"
)

type SourcePkg struct {
	PkgName, PkgVersion string
	Path                string
	Hash                [32]byte

	// Component is the upstream license component, filled before Evaluate.
	Component license.Component

	licenseHints []license.Hint

	Tar   build.Pkg
	GZip  build.Pkg
	XZ    build.Pkg
	LZip  build.Pkg
	BZip2 build.Pkg
	ZSTD  build.Pkg
}

// Name implements [build.Pkg].
func (s *SourcePkg) Name() string { return s.PkgName + "-src" }

// Version implements [build.Pkg].
func (s *SourcePkg) Version() string { return s.PkgVersion }

// Category implements [build.Pkg].
func (s *SourcePkg) Category() build.PkgCategory { return build.CategorySourceCode }

// Components implements the optional license component declaration.
func (s *SourcePkg) Components() []license.Component {
	c := s.Component
	c.Name = s.PkgName
	c.Version = s.PkgVersion
	return []license.Component{c}
}

// SetLicenseHint attaches a package-local license override. The reason is
// recorded in license evidence and bundle metadata.
func (s *SourcePkg) SetLicenseHint(expression, reason string) *SourcePkg {
	s.licenseHints = append(s.licenseHints, license.Hint{Expression: expression, Reason: reason})
	return s
}

// LicenseHint returns the effective local hint, rejecting conflicting hints
// attached by different consumers of the same source package.
func (s *SourcePkg) LicenseHint() (*license.Hint, error) {
	if len(s.licenseHints) == 0 {
		return nil, nil
	}
	h := s.licenseHints[0]
	for _, other := range s.licenseHints[1:] {
		if license.NormalizeExpression(other.Expression) != license.NormalizeExpression(h.Expression) {
			return nil, fmt.Errorf("conflicting license hints for %s-%s: %q vs %q", s.PkgName, s.PkgVersion, h.Expression, other.Expression)
		}
	}
	return &h, nil
}

// Evaluate implements [build.Pkg].
func (s *SourcePkg) Evaluate(ctx build.BuildContext) error {
	if err := s.checkCompressor(); err != nil {
		return err
	}
	ctx.InstallBuild(s.Tar)
	for _, pkg := range []build.Pkg{s.GZip, s.XZ, s.LZip, s.BZip2, s.ZSTD} {
		if pkg != nil {
			ctx.InstallBuild(pkg)
		}
	}

	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")

	path, err := ctx.InputFile(s.Path, filepath.Base(s.Path))
	if err != nil {
		return err
	}
	return ctx.Run("extract", "tar", "xvf", path, "-C", ctx.Output(), "--strip-components=1")
}

// checkCompressor verifies that the compressor needed by the archive format is
// present in the host provider.
func (s *SourcePkg) checkCompressor() error {
	name := filepath.Base(s.Path)
	var pkg build.Pkg
	var want string
	switch {
	case strings.HasSuffix(name, ".tar.gz"), strings.HasSuffix(name, ".tgz"):
		pkg, want = s.GZip, "gzip"
	case strings.HasSuffix(name, ".tar.xz"), strings.HasSuffix(name, ".txz"):
		pkg, want = s.XZ, "xz"
	case strings.HasSuffix(name, ".tar.bz2"), strings.HasSuffix(name, ".tbz2"):
		pkg, want = s.BZip2, "bzip2"
	case strings.HasSuffix(name, ".tar.zst"), strings.HasSuffix(name, ".tzst"):
		pkg, want = s.ZSTD, "zstd"
	case strings.HasSuffix(name, ".tar.lz"):
		pkg, want = s.LZip, "lzip"
	default:
		return nil
	}
	if pkg == nil {
		return fmt.Errorf("source: extracting %s requires the %s package", name, want)
	}
	return nil
}

var _ build.Pkg = (*SourcePkg)(nil)
