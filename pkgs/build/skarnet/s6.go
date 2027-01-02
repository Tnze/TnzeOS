package skarnet

import (
	"fmt"
	"path/filepath"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/build/source"
	"github.com/Tnze/TnzeOS/pkgs/build/gnu"
)

// https://skarnet.org/software/s6/s6-2.15.1.1.tar.gz

// S6Pkg builds s6, the process supervision suite.
type S6Pkg struct {
	Source build.Pkg
	skarnetTools

	Skalibs  build.Pkg
	Execline build.Pkg

	// Target is the GNU triplet of the target for cross builds. Empty means a
	// native build.
	Target string
	// PkgName overrides the package name used in the output path.
	PkgName string
}

// S6FromSource fetches the s6 source and resolves its build dependencies.
func S6FromSource(hostPkgs, targetPkgs build.PkgProvider, sourceManager *source.SourceManager, triplets gnu.PlatformTriplets) (*S6Pkg, error) {
	src, err := sourceManager.Fetch("s6")
	if err != nil {
		return nil, fmt.Errorf("failed to fetch source code for s6: %w", err)
	}
	tools, err := loadSkarnetTools(hostPkgs, targetPkgs, triplets)
	if err != nil {
		return nil, fmt.Errorf("failed to fill dependencies for s6: %w", err)
	}
	var skalibs, execline build.Pkg
	if err := build.Assign(&skalibs, targetPkgs, "skalibs"); err != nil {
		return nil, fmt.Errorf("failed to fill dependencies for s6: %w", err)
	}
	if err := build.Assign(&execline, targetPkgs, "execline"); err != nil {
		return nil, fmt.Errorf("failed to fill dependencies for s6: %w", err)
	}
	return &S6Pkg{
		Source:       src,
		skarnetTools: tools,
		Skalibs:      skalibs,
		Execline:     execline,
		Target:       crossTarget(triplets),
	}, nil
}

// Name implements [build.Pkg].
func (p *S6Pkg) Name() string {
	if p.PkgName != "" {
		return p.PkgName
	}
	return "s6"
}

// Version implements [build.Pkg].
func (p *S6Pkg) Version() string { return p.Source.Version() }

// Category implements [build.Pkg].
func (p *S6Pkg) Category() build.PkgCategory { return build.CategoryDefault }

// Evaluate implements [build.Pkg].
func (p *S6Pkg) Evaluate(ctx build.BuildContext) error {
	p.installBuild(ctx)
	ctx.InstallSysroot(p.Skalibs)
	ctx.InstallSysroot(p.Execline)
	p.installRuntime(ctx)

	src, err := ctx.WritableInputPkg(p.Source, "source")
	if err != nil {
		return err
	}

	p.setEnv(ctx)
	args := []string{
		filepath.Join(src, "configure"),
		"--prefix=/usr",
		"--with-include=/sysroot/usr/include",
		"--with-lib=/sysroot/usr/lib",
		"--with-sysdeps=/sysroot/usr/lib/skalibs/sysdeps",
	}
	if p.Target != "" {
		args = append(args, "--host="+p.Target)
	}
	if err := ctx.Run("configure", args...); err != nil {
		return err
	}
	makeArgs := append([]string{"make", "-C", src}, p.makeToolArgs()...)
	if err := ctx.Run("make", makeArgs...); err != nil {
		return err
	}
	return ctx.Run("make-install", append(makeArgs, "install", "DESTDIR="+ctx.Output())...)
}

var _ build.Pkg = (*S6Pkg)(nil)
