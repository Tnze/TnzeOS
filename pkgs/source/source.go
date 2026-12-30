package source

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/Tnze/TnzeOS/build"
)

type SourcePkg struct {
	PkgName, PkgVersion string
	Path                string
	Hash                [32]byte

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
