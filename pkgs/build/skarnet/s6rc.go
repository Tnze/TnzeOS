package skarnet

import (
	"fmt"
	"path/filepath"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/build/source"
	"github.com/Tnze/TnzeOS/pkgs/build/gnu"
)

// https://skarnet.org/software/s6-rc/s6-rc-0.8.0.0.tar.gz

// S6RCPkg builds s6-rc, the service manager for s6.
type S6RCPkg struct {
	Source build.Pkg
	skarnetTools

	Skalibs  build.Pkg
	Execline build.Pkg
	S6       build.Pkg

	// Target is the GNU triplet of the target for cross builds. Empty means a
	// native build.
	Target string
	// PkgName overrides the package name used in the output path.
	PkgName string
	// ExcludeUpdate removes s6-rc-update from the installed output. It is
	// used when the compiled service database is shipped without its source
	// definitions, where s6-rc-update is not useful.
	ExcludeUpdate bool
}

// S6RCFromSource fetches the s6-rc source and resolves its build dependencies.
func S6RCFromSource(hostPkgs, targetPkgs build.PkgProvider, sourceManager *source.SourceManager, triplets gnu.PlatformTriplets) (*S6RCPkg, error) {
	src, err := sourceManager.Fetch("s6-rc")
	if err != nil {
		return nil, fmt.Errorf("failed to fetch source code for s6-rc: %w", err)
	}
	tools, err := loadSkarnetTools(hostPkgs, targetPkgs, triplets)
	if err != nil {
		return nil, fmt.Errorf("failed to fill dependencies for s6-rc: %w", err)
	}
	var skalibs, execline, s6 build.Pkg
	if err := build.Assign(&skalibs, targetPkgs, "skalibs"); err != nil {
		return nil, fmt.Errorf("failed to fill dependencies for s6-rc: %w", err)
	}
	if err := build.Assign(&execline, targetPkgs, "execline"); err != nil {
		return nil, fmt.Errorf("failed to fill dependencies for s6-rc: %w", err)
	}
	if err := build.Assign(&s6, targetPkgs, "s6"); err != nil {
		return nil, fmt.Errorf("failed to fill dependencies for s6-rc: %w", err)
	}
	return &S6RCPkg{
		Source:       src,
		skarnetTools: tools,
		Skalibs:      skalibs,
		Execline:     execline,
		S6:           s6,
		Target:       crossTarget(triplets),
	}, nil
}

// Name implements [build.Pkg].
func (p *S6RCPkg) Name() string {
	if p.PkgName != "" {
		return p.PkgName
	}
	return "s6-rc"
}

// Version implements [build.Pkg].
func (p *S6RCPkg) Version() string { return p.Source.Version() }

// Category implements [build.Pkg].
func (p *S6RCPkg) Category() build.PkgCategory { return build.CategoryDefault }

// Evaluate implements [build.Pkg].
func (p *S6RCPkg) Evaluate(ctx build.BuildContext) error {
	p.installBuild(ctx)
	ctx.InstallSysroot(p.Skalibs)
	ctx.InstallSysroot(p.Execline)
	ctx.InstallSysroot(p.S6)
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
	if err := ctx.Run("make-install", append(makeArgs, "install", "DESTDIR="+ctx.Output())...); err != nil {
		return err
	}
	if p.ExcludeUpdate {
		return ctx.Run("remove-s6-rc-update", "rm", "-f",
			filepath.Join(ctx.Output(), "usr", "bin", "s6-rc-update"),
			filepath.Join(ctx.Output(), "usr", "sbin", "s6-rc-update"),
			filepath.Join(ctx.Output(), "bin", "s6-rc-update"),
			filepath.Join(ctx.Output(), "sbin", "s6-rc-update"),
		)
	}
	return nil
}

var _ build.Pkg = (*S6RCPkg)(nil)
