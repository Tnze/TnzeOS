package readline

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/build/source"
	"github.com/Tnze/TnzeOS/pkgs/gnu"
)

// https://ftp.gnu.org/gnu/readline/readline-8.3.tar.gz

// ReadlinePkg builds GNU readline.
type ReadlinePkg struct {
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

	LibC build.Pkg `dep-type:"runtime" dep-name:"glibc|musl"`

	// NCurses provides the termcap functions used by readline.
	NCurses build.Pkg `dep-type:"runtime" dep-name:"ncurses"`

	PlatformTriplets gnu.PlatformTriplets
}

func FromSource(hostPkgs, targetPkgs build.PkgProvider, sourceManager *source.SourceManager, triplets gnu.PlatformTriplets) (*ReadlinePkg, error) {
	source, err := sourceManager.Fetch("readline")
	if err != nil {
		return nil, fmt.Errorf("failed to fetch source code for readline: %w", err)
	}

	var pkg ReadlinePkg
	pkg.Source = source
	pkg.PlatformTriplets = triplets
	if pkg.CC, err = build.SelectToolchain(hostPkgs, triplets.Host); err != nil {
		return nil, fmt.Errorf("failed to select C toolchain for readline: %w", err)
	}

	if err := build.FillDeps(hostPkgs, targetPkgs, &pkg); err != nil {
		return nil, fmt.Errorf("failed to fill dependencies for readline: %w", err)
	}
	return &pkg, nil
}

// Name implements [build.Pkg].
func (r *ReadlinePkg) Name() string { return "readline" }

// Version implements [build.Pkg].
func (r *ReadlinePkg) Version() string { return r.Source.Version() }

// Category implements [build.Pkg].
func (r *ReadlinePkg) Category() build.PkgCategory { return build.CategoryDefault }

// Evaluate implements [build.Pkg].
func (r *ReadlinePkg) Evaluate(ctx build.BuildContext) error {
	ctx.InstallBuild(r.Bash)
	ctx.InstallBuild(r.BinUtils)
	ctx.InstallBuild(r.CoreUtils)
	ctx.InstallBuild(r.DiffUtils)
	ctx.InstallBuild(r.FindUtils)
	ctx.InstallBuild(r.UtilLinux)
	ctx.InstallBuild(r.GAwk)
	ctx.InstallBuild(r.Grep)
	ctx.InstallBuild(r.Sed)
	if r.CC.ToolchainBundle != nil {
		ctx.InstallBuild(r.CC)
	}
	ctx.InstallBuild(r.Make)
	ctx.InstallSysroot(r.LibC)
	ctx.InstallSysroot(r.NCurses)
	if r.PlatformTriplets.HostRunnable() {
		ctx.InstallBuild(r.LibC)
		ctx.InstallBuild(r.NCurses)
	}

	src, err := ctx.InputPkg(r.Source, "source")
	if err != nil {
		return err
	}

	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	ctx.SetEnv("MAKEFLAGS", "--jobserver-auth=fifo:"+ctx.JobServer())
	ctx.SetEnv("CFLAGS", strings.Join(slices.Concat(r.CC.CFLAGS, []string{"--sysroot=/sysroot"}), " "))
	ctx.SetEnv("CXXFLAGS", strings.Join(slices.Concat(r.CC.CXXFLAGS, []string{"--sysroot=/sysroot"}), " "))
	ctx.SetEnv("LDFLAGS", strings.Join(slices.Concat(r.CC.LDFLAGS, []string{"--sysroot=/sysroot"}), " "))

	cmdline := []string{
		filepath.Join(src, "configure"),
		"--prefix=/usr",
		"--with-sysroot=/sysroot",
		r.PlatformTriplets.BuildArg(),
		r.PlatformTriplets.HostArg(),
		"--with-curses",
		"--with-shared-termcap-library",
		"CC=" + r.CC.CC,
	}

	if err := ctx.Run("configure", cmdline...); err != nil {
		return err
	}
	if err := ctx.Run("make", "make"); err != nil {
		return err
	}
	return ctx.Run("make-install", "make", "install", "DESTDIR="+ctx.Output())
}

var _ build.Pkg = (*ReadlinePkg)(nil)
