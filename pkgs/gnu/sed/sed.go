package sed

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/build/source"
	"github.com/Tnze/TnzeOS/pkgs/gnu"
)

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

	CC   build.Toolchain `dep-type:"build"`
	Make build.Pkg       `dep-type:"build" dep-name:"make"`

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

	if pkg.CC, err = build.SelectToolchain(hostPkgs, triplets.Host); err != nil {
		return nil, fmt.Errorf("failed to select C toolchain for sed: %w", err)
	}
	if err := build.FillDeps(hostPkgs, targetPkgs, &pkg); err != nil {
		return nil, fmt.Errorf("failed to fill dependencies for sed: %w", err)
	}
	return &pkg, nil
}

// Name implements [build.Pkg].
func (s *SedPkg) Name() string { return "sed" }

// Version implements [build.Pkg].
func (s *SedPkg) Version() string { return s.Source.Version() }

// Category implements [build.Pkg].
func (s *SedPkg) Category() build.PkgCategory { return build.CategoryDefault }

// Evaluate implements [build.Pkg].
func (s *SedPkg) Evaluate(ctx build.BuildContext) error {
	ctx.InstallBuild(s.Bash)
	ctx.InstallBuild(s.BinUtils)
	ctx.InstallBuild(s.CoreUtils)
	ctx.InstallBuild(s.DiffUtils)
	ctx.InstallBuild(s.FindUtils)
	ctx.InstallBuild(s.UtilLinux)
	ctx.InstallBuild(s.GAwk)
	ctx.InstallBuild(s.Grep)
	ctx.InstallBuild(s.Sed)
	if s.CC.ToolchainBundle != nil {
		ctx.InstallBuild(s.CC)
	}
	ctx.InstallBuild(s.Make)
	ctx.InstallSysroot(s.LibC)
	if s.PlatformTriplets.HostRunnable() {
		ctx.InstallBuild(s.LibC)
	}

	src, err := ctx.InputPkg(s.Source, "source")
	if err != nil {
		return err
	}

	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	ctx.SetEnv("MAKEFLAGS", "--jobserver-auth=fifo:"+ctx.JobServer())
	ctx.SetEnv("CFLAGS", strings.Join(slices.Concat(s.CC.CFLAGS, []string{"--sysroot=/sysroot"}), " "))
	ctx.SetEnv("CXXFLAGS", strings.Join(slices.Concat(s.CC.CXXFLAGS, []string{"--sysroot=/sysroot"}), " "))
	ctx.SetEnv("LDFLAGS", strings.Join(slices.Concat(s.CC.LDFLAGS, []string{"--sysroot=/sysroot"}), " "))

	cmdline := []string{
		filepath.Join(src, "configure"),
		"--prefix=/usr",
		"--with-sysroot=/sysroot",
		s.PlatformTriplets.BuildArg(),
		s.PlatformTriplets.HostArg(),
		s.PlatformTriplets.TargetArg(),
		"--disable-nls",
	}
	cmdline = append(cmdline, "CC="+s.CC.CC)
	if err := ctx.Run("configure", cmdline...); err != nil {
		return err
	}
	if err := ctx.Run("make", "make"); err != nil {
		return err
	}
	return ctx.Run("make-install", "make", "install", "DESTDIR="+ctx.Output())
}

var _ build.Pkg = (*SedPkg)(nil)
