package skarnet

import (
	"fmt"
	"path/filepath"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/build/source"
	"github.com/Tnze/TnzeOS/pkgs/build/gnu"
)

// https://skarnet.org/software/skalibs/skalibs-2.16.0.0.tar.gz

// SkalibsPkg builds skalibs, the C library used by the skarnet.org software.
type SkalibsPkg struct {
	Source build.Pkg
	skarnetTools

	// Target is the GNU triplet of the target for cross builds. Empty means a
	// native build.
	Target string
	// PkgName overrides the package name used in the output path.
	PkgName string
}

// SkalibsFromSource fetches the skalibs source and resolves its build
// dependencies.
func SkalibsFromSource(hostPkgs, targetPkgs build.PkgProvider, sourceManager *source.SourceManager, triplets gnu.PlatformTriplets) (*SkalibsPkg, error) {
	src, err := sourceManager.Fetch("skalibs")
	if err != nil {
		return nil, fmt.Errorf("failed to fetch source code for skalibs: %w", err)
	}
	tools, err := loadSkarnetTools(hostPkgs, targetPkgs, triplets)
	if err != nil {
		return nil, fmt.Errorf("failed to fill dependencies for skalibs: %w", err)
	}
	return &SkalibsPkg{
		Source:       src,
		skarnetTools: tools,
		Target:       crossTarget(triplets),
	}, nil
}

// args returns the configure arguments for the selected build mode.
func (p *SkalibsPkg) args() []string {
	args := []string{"--prefix=/usr"}
	if p.Target != "" {
		// Runtime sysdeps that skalibs cannot autodetect when cross-compiling.
		// The values describe a modern Linux target.
		args = append(args,
			"--with-sysdep-devurandom=yes",
			"--with-sysdep-posixspawnearlyreturn=no",
			"--with-sysdep-procselfexe=/proc/self/exe",
			"--with-sysdep-selectinfinite=yes",
		)
	}
	return args
}

// Name implements [build.Pkg].
func (p *SkalibsPkg) Name() string {
	if p.PkgName != "" {
		return p.PkgName
	}
	return "skalibs"
}

// Version implements [build.Pkg].
func (p *SkalibsPkg) Version() string { return p.Source.Version() }

// Category implements [build.Pkg].
func (p *SkalibsPkg) Category() build.PkgCategory { return build.CategoryDefault }

// Evaluate implements [build.Pkg].
func (p *SkalibsPkg) Evaluate(ctx build.BuildContext) error {
	p.installBuild(ctx)
	p.installRuntime(ctx)

	src, err := ctx.WritableInputPkg(p.Source, "source")
	if err != nil {
		return err
	}

	p.setEnv(ctx)
	args := append([]string{filepath.Join(src, "configure")}, p.args()...)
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

var _ build.Pkg = (*SkalibsPkg)(nil)
