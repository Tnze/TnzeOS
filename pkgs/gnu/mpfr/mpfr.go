package mpfr

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/build/source"
	"github.com/Tnze/TnzeOS/pkgs/gnu"
)

// https://www.mpfr.org/mpfr-current/mpfr-4.2.2.tar.xz

// MPFRPkg builds GNU MPFR.
type MPFRPkg struct {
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

	// GMP is mounted in the sysroot so the target compiler can find it in a
	// cross build. Native builds read it from the same place.
	GMP build.Pkg `dep-type:"sysroot" dep-name:"gmp"`

	CC   build.Toolchain `dep-type:"build"`
	Make build.Pkg       `dep-type:"build" dep-name:"make"`

	PlatformTriplets   gnu.PlatformTriplets
	ExtraConfigureArgs []string
}

func FromSource(hostPkgs, targetPkgs build.PkgProvider, sourceManager *source.SourceManager, triplets gnu.PlatformTriplets) (*MPFRPkg, error) {
	source, err := sourceManager.Fetch("mpfr")
	if err != nil {
		return nil, fmt.Errorf("failed to fetch source code for mpfr: %w", err)
	}

	var pkg MPFRPkg
	pkg.Source = source
	pkg.PlatformTriplets = triplets

	if pkg.CC, err = build.SelectToolchain(hostPkgs, triplets.Host); err != nil {
		return nil, fmt.Errorf("failed to select C toolchain for mpfr: %w", err)
	}
	if err := build.FillDeps(hostPkgs, targetPkgs, &pkg); err != nil {
		return nil, fmt.Errorf("failed to fill dependencies for mpfr: %w", err)
	}
	return &pkg, nil
}

// Name implements [build.Pkg].
func (m *MPFRPkg) Name() string { return "mpfr" }

// Version implements [build.Pkg].
func (m *MPFRPkg) Version() string { return m.Source.Version() }

// Category implements [build.Pkg].
func (m *MPFRPkg) Category() build.PkgCategory { return build.CategoryDefault }

// Evaluate implements [build.Pkg].
func (m *MPFRPkg) Evaluate(ctx build.BuildContext) error {
	ctx.InstallBuild(m.Bash)
	ctx.InstallBuild(m.BinUtils)
	ctx.InstallBuild(m.CoreUtils)
	ctx.InstallBuild(m.DiffUtils)
	ctx.InstallBuild(m.FindUtils)
	ctx.InstallBuild(m.UtilLinux)
	ctx.InstallBuild(m.GAwk)
	ctx.InstallBuild(m.Grep)
	ctx.InstallBuild(m.Sed)
	ctx.InstallSysroot(m.GMP)
	if m.CC.ToolchainBundle != nil {
		ctx.InstallBuild(m.CC)
	}
	ctx.InstallBuild(m.Make)

	src, err := ctx.InputPkg(m.Source, "source")
	if err != nil {
		return err
	}

	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	ctx.SetEnv("MAKEFLAGS", "--jobserver-auth=fifo:"+ctx.JobServer())
	ctx.SetEnv("CFLAGS", strings.Join(slices.Concat(m.CC.CFLAGS, []string{"--sysroot=/sysroot"}), " "))
	ctx.SetEnv("CXXFLAGS", strings.Join(slices.Concat(m.CC.CXXFLAGS, []string{"--sysroot=/sysroot"}), " "))
	ctx.SetEnv("LDFLAGS", strings.Join(slices.Concat(m.CC.LDFLAGS, []string{"--sysroot=/sysroot"}), " "))

	args := []string{
		filepath.Join(src, "configure"),
		"--prefix=/usr",
		"--with-sysroot=/sysroot",
		m.PlatformTriplets.BuildArg(),
		m.PlatformTriplets.HostArg(),
	}
	args = append(args, m.ExtraConfigureArgs...)
	args = append(args, "CC="+m.CC.CC)

	if err := ctx.Run("configure", args...); err != nil {
		return err
	}

	if err := ctx.Run("make", "make"); err != nil {
		return err
	}
	return ctx.Run("make-install", "make", "install", "DESTDIR="+ctx.Output())
}

var _ build.Pkg = (*MPFRPkg)(nil)
