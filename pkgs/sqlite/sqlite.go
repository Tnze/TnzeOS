package sqlite

import (
	"fmt"
	"path/filepath"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/build/source"
	"github.com/Tnze/TnzeOS/pkgs/gnu"
)

// SQLitePkg builds SQLite.
type SQLitePkg struct {
	Source build.Pkg `dep-type:"input"`

	Bash      build.Pkg `dep-type:"build" dep-name:"bash"`
	BinUtils  build.Pkg `dep-type:"build" dep-name:"binutils"`
	CoreUtils build.Pkg `dep-type:"build" dep-name:"coreutils"`
	DiffUtils build.Pkg `dep-type:"build" dep-name:"diffutils"`
	FindUtils build.Pkg `dep-type:"build" dep-name:"findutils"`
	UtilLinux build.Pkg `dep-type:"build" dep-name:"util-linux"`

	GAwk build.Pkg `dep-type:"build" dep-name:"gawk"`
	Grep build.Pkg `dep-type:"build" dep-name:"grep"`
	Sed  build.Pkg `dep-type:"build" dep-name:"sed"`

	CC     build.CCPkg `dep-type:"build" dep-name:"gcc|clang"`
	HostCC build.Pkg   `dep-type:"build" dep-name:"gcc|clang"`
	Make   build.Pkg   `dep-type:"build" dep-name:"make"`

	LibC build.Pkg `dep-type:"runtime" dep-name:"glibc|musl"`

	PlatformTriplets gnu.PlatformTriplets
}

func FromSource(hostPkgs, targetPkgs build.PkgProvider, sourceManager *source.SourceManager, triplets gnu.PlatformTriplets) (*SQLitePkg, error) {
	source, err := sourceManager.Fetch("sqlite")
	if err != nil {
		return nil, fmt.Errorf("failed to fetch source code for sqlite: %w", err)
	}

	var pkg SQLitePkg
	pkg.Source = source
	pkg.PlatformTriplets = triplets

	if err := build.FillDeps(hostPkgs, targetPkgs, &pkg); err != nil {
		return nil, fmt.Errorf("failed to fill dependencies for sqlite: %w", err)
	}
	return &pkg, nil
}

// Descriptor implements [build.Pkg].
func (s *SQLitePkg) Descriptor() *build.PkgDesc {
	return build.Descriptor("sqlite", s.Source.Descriptor().Version, build.CategoryDefault, s)
}

// Evaluate implements [build.Pkg].
func (s *SQLitePkg) Evaluate(ctx build.BuildContext) error {
	src, err := ctx.Input(build.OutputPath(s.Source))
	if err != nil {
		return err
	}

	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	ctx.SetEnv("LD_LIBRARY_PATH", "/usr/lib64:/usr/lib")
	ctx.SetEnv("MAKEFLAGS", "--jobserver-auth=fifo:"+ctx.JobServer())

	if cc, ok := s.HostCC.(build.CCPkg); ok {
		ctx.SetEnv("HOSTCC", cc.CC())
	}

	cmdline := []string{
		filepath.Join(src, "configure"),
		"--prefix=/usr",
		s.PlatformTriplets.BuildArg(),
		s.PlatformTriplets.HostArg(),
		"CC=" + s.CC.CC(),
	}

	if err := ctx.Run(cmdline...); err != nil {
		return err
	}
	if err := ctx.Run("make"); err != nil {
		return err
	}
	return ctx.Run("make", "install", "DESTDIR="+ctx.Output())
}

var _ build.Pkg = (*SQLitePkg)(nil)
