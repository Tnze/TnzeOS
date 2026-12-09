package sed

import (
	"fmt"
	"path/filepath"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/build/source"
	"github.com/Tnze/TnzeOS/pkgs/gnu"
)

const Version = "4.10"

// https://ftp.gnu.org/gnu/sed/sed-4.10.tar.xz

// SedPkg builds GNU sed.
type SedPkg struct {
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

	CC   build.CCPkg `dep-type:"build" dep-name:"gcc|clang"`
	Make build.Pkg   `dep-type:"build" dep-name:"make"`

	LibC             build.Pkg `dep-type:"runtime" dep-name:"glibc|musl"`
	PlatformTriplets gnu.PlatformTriplets
}

func FromSource(hostPkgs, targetPkgs build.PkgProvider, sourceManager *source.SourceManager, triplets gnu.PlatformTriplets) (*SedPkg, error) {
	source, err := sourceManager.Fetch("sed")
	if err != nil {
		return nil, fmt.Errorf("failed to fetch source code for sed: %w", err)
	}

	var pkg SedPkg
	pkg.Source = source
	pkg.PlatformTriplets = triplets

	if err := build.FillDeps(hostPkgs, targetPkgs, &pkg); err != nil {
		return nil, fmt.Errorf("failed to fill dependencies for sed: %w", err)
	}
	return &pkg, nil
}

// Descriptor implements [build.Pkg].
func (s *SedPkg) Descriptor() *build.PkgDesc {
	return build.Descriptor("sed", s.Source.Descriptor().Version, build.CategoryDefault, s)
}

// Evaluate implements [build.Pkg].
func (s *SedPkg) Evaluate(ctx build.BuildContext) error {
	src, err := ctx.Input(build.OutputPath(s.Source))
	if err != nil {
		return err
	}

	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	ctx.SetEnv("LD_LIBRARY_PATH", "/usr/lib64:/usr/lib")
	ctx.SetEnv("MAKEFLAGS", "--jobserver-auth=fifo:"+ctx.JobServer())

	cmdline := []string{
		filepath.Join(src, "configure"),
		"--prefix=/usr",
		"--with-sysroot=/sysroot",
		s.PlatformTriplets.BuildArg(),
		s.PlatformTriplets.HostArg(),
		s.PlatformTriplets.TargetArg(),
		"--disable-nls",
	}
	cmdline = append(cmdline, "CC="+s.CC.CC())
	if err := ctx.Run(cmdline...); err != nil {
		return err
	}
	if err := ctx.Run("make"); err != nil {
		return err
	}
	return ctx.Run("make", "install", "DESTDIR="+ctx.Output())
}

var _ build.Pkg = (*SedPkg)(nil)
