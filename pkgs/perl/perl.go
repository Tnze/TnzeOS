package perl

import (
	"fmt"
	"strings"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/build/source"
	"github.com/Tnze/TnzeOS/pkgs/gnu"
)

// https://www.cpan.org/src/5.0/perl-5.44.0.tar.gz

// PerlPkg builds Perl. It is needed to run OpenSSL's Configure script.
type PerlPkg struct {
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

	PlatformTriplets gnu.PlatformTriplets
}

func FromSource(hostPkgs, targetPkgs build.PkgProvider, sourceManager *source.SourceManager, triplets gnu.PlatformTriplets) (*PerlPkg, error) {
	source, err := sourceManager.Fetch("perl")
	if err != nil {
		return nil, fmt.Errorf("failed to fetch source code for perl: %w", err)
	}

	var pkg PerlPkg
	pkg.Source = source
	pkg.PlatformTriplets = triplets

	// Perl runs on the build machine to configure OpenSSL, so use the build
	// toolchain.
	if pkg.CC, err = build.SelectToolchain(hostPkgs, triplets.Build); err != nil {
		return nil, fmt.Errorf("failed to select build toolchain for perl: %w", err)
	}

	if err := build.FillDeps(hostPkgs, targetPkgs, &pkg); err != nil {
		return nil, fmt.Errorf("failed to fill dependencies for perl: %w", err)
	}
	return &pkg, nil
}

// Name implements [build.Pkg].
func (p *PerlPkg) Name() string { return "perl" }

// Version implements [build.Pkg].
func (p *PerlPkg) Version() string { return p.Source.Version() }

// Category implements [build.Pkg].
func (p *PerlPkg) Category() build.PkgCategory { return build.CategoryDefault }

// Evaluate implements [build.Pkg].
func (p *PerlPkg) Evaluate(ctx build.BuildContext) error {
	ctx.InstallBuild(p.Bash)
	ctx.InstallBuild(p.BinUtils)
	ctx.InstallBuild(p.CoreUtils)
	ctx.InstallBuild(p.DiffUtils)
	ctx.InstallBuild(p.FindUtils)
	ctx.InstallBuild(p.UtilLinux)
	ctx.InstallBuild(p.GAwk)
	ctx.InstallBuild(p.Grep)
	ctx.InstallBuild(p.Sed)
	ctx.InstallBuild(p.CC)
	ctx.InstallBuild(p.Make)
	ctx.InstallSysroot(p.LibC)
	if p.PlatformTriplets.HostRunnable() {
		ctx.InstallBuild(p.LibC)
	}

	src, err := ctx.InputPkg(p.Source, "source")
	if err != nil {
		return err
	}

	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	ctx.SetEnv("MAKEFLAGS", "--jobserver-auth=fifo:"+ctx.JobServer())

	// Invoke Configure through an absolute path: Configure locates its source
	// tree from $0.
	cmdline := []string{
		"cp", "-a", src, "src", "&&",
		"cd", "src", "&&",
		"./Configure",
		"-des",
		"-Dprefix=/usr",
		"-Dsysroot=/sysroot",
		"-Dcc=" + p.CC.CC,
	}

	cmdline = append(cmdline, "&&", "make", "install", "DESTDIR="+ctx.Output())

	if err := ctx.Run("configure-install", "bash", "-c", strings.Join(cmdline, " ")); err != nil {
		return err
	}
	return nil
}

var _ build.Pkg = (*PerlPkg)(nil)
