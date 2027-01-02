package skarnet

import (
	"fmt"
	"path/filepath"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/build/source"
	"github.com/Tnze/TnzeOS/pkgs/build/gnu"
)

// https://skarnet.org/software/execline/execline-2.10.0.0.tar.gz

// ExeclinePkg builds execline, the scripting language used by s6.
type ExeclinePkg struct {
	Source build.Pkg
	skarnetTools

	Skalibs build.Pkg

	// Target is the GNU triplet of the target for cross builds. Empty means a
	// native build.
	Target string
	// PkgName overrides the package name used in the output path.
	PkgName string
}

// ExeclineFromSource fetches the execline source and resolves its build
// dependencies.
func ExeclineFromSource(hostPkgs, targetPkgs build.PkgProvider, sourceManager *source.SourceManager, triplets gnu.PlatformTriplets) (*ExeclinePkg, error) {
	src, err := sourceManager.Fetch("execline")
	if err != nil {
		return nil, fmt.Errorf("failed to fetch source code for execline: %w", err)
	}
	tools, err := loadSkarnetTools(hostPkgs, targetPkgs, triplets)
	if err != nil {
		return nil, fmt.Errorf("failed to fill dependencies for execline: %w", err)
	}
	var skalibs build.Pkg
	if err := build.Assign(&skalibs, targetPkgs, "skalibs"); err != nil {
		return nil, fmt.Errorf("failed to fill dependencies for execline: %w", err)
	}
	return &ExeclinePkg{
		Source:       src,
		skarnetTools: tools,
		Skalibs:      skalibs,
		Target:       crossTarget(triplets),
	}, nil
}

// Name implements [build.Pkg].
func (p *ExeclinePkg) Name() string {
	if p.PkgName != "" {
		return p.PkgName
	}
	return "execline"
}

// Version implements [build.Pkg].
func (p *ExeclinePkg) Version() string { return p.Source.Version() }

// Category implements [build.Pkg].
func (p *ExeclinePkg) Category() build.PkgCategory { return build.CategoryDefault }

// Evaluate implements [build.Pkg].
func (p *ExeclinePkg) Evaluate(ctx build.BuildContext) error {
	p.installBuild(ctx)
	ctx.InstallSysroot(p.Skalibs)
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

var _ build.Pkg = (*ExeclinePkg)(nil)
