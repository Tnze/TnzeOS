package skarnet

import (
	"fmt"
	"path/filepath"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/build/source"
	"github.com/Tnze/TnzeOS/pkgs/build/gnu"
)

// https://skarnet.org/software/s6-linux-init/s6-linux-init-1.2.0.2.tar.gz

// S6LinuxInitPkg builds s6-linux-init, the s6-based init for Linux.
type S6LinuxInitPkg struct {
	Source build.Pkg
	skarnetTools

	// Skalibs, Execline and S6 provide the headers, static libraries and
	// runtime programs used by s6-linux-init and its init scripts.
	Skalibs  build.Pkg
	Execline build.Pkg
	S6       build.Pkg

	// Target is the GNU triplet of the target for cross builds. Empty means a
	// native build.
	Target string
	// PkgName overrides the package name used in the output path.
	PkgName string
}

// S6LinuxInitFromSource fetches the s6-linux-init source and resolves its
// build dependencies.
func S6LinuxInitFromSource(hostPkgs, targetPkgs build.PkgProvider, sourceManager *source.SourceManager, triplets gnu.PlatformTriplets) (*S6LinuxInitPkg, error) {
	src, err := sourceManager.Fetch("s6-linux-init")
	if err != nil {
		return nil, fmt.Errorf("failed to fetch source code for s6-linux-init: %w", err)
	}
	tools, err := loadSkarnetTools(hostPkgs, targetPkgs, triplets)
	if err != nil {
		return nil, fmt.Errorf("failed to fill dependencies for s6-linux-init: %w", err)
	}
	var skalibs, execline, s6 build.Pkg
	if err := build.Assign(&skalibs, targetPkgs, "skalibs"); err != nil {
		return nil, fmt.Errorf("failed to fill dependencies for s6-linux-init: %w", err)
	}
	if err := build.Assign(&execline, targetPkgs, "execline"); err != nil {
		return nil, fmt.Errorf("failed to fill dependencies for s6-linux-init: %w", err)
	}
	if err := build.Assign(&s6, targetPkgs, "s6"); err != nil {
		return nil, fmt.Errorf("failed to fill dependencies for s6-linux-init: %w", err)
	}
	return &S6LinuxInitPkg{
		Source:       src,
		skarnetTools: tools,
		Skalibs:      skalibs,
		Execline:     execline,
		S6:           s6,
		Target:       crossTarget(triplets),
	}, nil
}

// Name implements [build.Pkg].
func (p *S6LinuxInitPkg) Name() string {
	if p.PkgName != "" {
		return p.PkgName
	}
	return "s6-linux-init"
}

// Version implements [build.Pkg].
func (p *S6LinuxInitPkg) Version() string { return p.Source.Version() }

// Category implements [build.Pkg].
func (p *S6LinuxInitPkg) Category() build.PkgCategory { return build.CategoryDefault }

// Evaluate implements [build.Pkg].
func (p *S6LinuxInitPkg) Evaluate(ctx build.BuildContext) error {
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
		"--sysconfdir=/etc",
		"--skeldir=/etc/s6-linux-init/skel",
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

var _ build.Pkg = (*S6LinuxInitPkg)(nil)
