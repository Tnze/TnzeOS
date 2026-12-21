package s6

import (
	"path/filepath"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/pkgs/autoconf"
	"github.com/Tnze/TnzeOS/pkgs/source"
)

// https://skarnet.org/software/s6/s6-2.15.1.1.tar.gz

var configureArgs = []string{
	"--prefix=/usr",
	"--with-include=/sysroot/usr/include",
	"--with-lib=/sysroot/usr/lib",
	"--with-sysdeps=/sysroot/usr/lib/skalibs/sysdeps",
}

// S6Pkg builds s6, the process supervision suite.
type S6Pkg struct {
	Source *source.SourcePkg `dep-type:"input"`
	Base   build.Pkg         `dep-type:"build" dep-name:"base"`

	Skalibs  build.Pkg `dep-type:"sysroot,runtime" dep-name:"skalibs"`
	Execline build.Pkg `dep-type:"sysroot,runtime" dep-name:"execline"`

	// CC and TargetBinUtils are the compiler and binutils used to build. They
	// have no dep-name tag, so [build.FillDeps] cannot fill them and rejects
	// nil fields: set them before calling it, also for a native build.
	CC             build.Pkg `dep-type:"build"`
	TargetBinUtils build.Pkg `dep-type:"build"`
	// LibC and KernelHeaders provide the target sysroot for cross builds.
	LibC          build.Pkg `dep-type:"sysroot,runtime"`
	KernelHeaders build.Pkg `dep-type:"sysroot"`

	// Target is the GNU triplet of the target for cross builds. Empty means a
	// native build.
	Target string
	// Name overrides the package name used in the output path.
	Name string
}

// Descriptor implements [build.Pkg].
func (p *S6Pkg) Descriptor() *build.PkgDesc {
	name := p.Name
	if name == "" {
		name = "s6"
	}
	desc := build.Descriptor(name, p.Source.Version, build.CategoryDefault, p)
	// Target and Name are struct fields and are hashed automatically; only the
	// package-level configure flags need to be written by hand.
	autoconf.Config(desc.ExtraConfig, configureArgs, nil)
	return desc
}

// Evaluate implements [build.Pkg].
func (p *S6Pkg) Evaluate(ctx build.BuildContext) error {
	src, err := ctx.Input(build.OutputPath(p.Source), "source")
	if err != nil {
		return err
	}

	// The skarnet.org build system writes config.mak next to the sources.
	const workSrc = "source"
	if err := ctx.Run("cp", "-a", src, workSrc); err != nil {
		return err
	}

	autoconf.Setup(ctx)
	args := append([]string{filepath.Join(workSrc, "configure")}, configureArgs...)
	if p.Target != "" {
		args = append(args, "--host="+p.Target)
	}
	if err := ctx.Run(args...); err != nil {
		return err
	}
	if err := ctx.Run("make", "-C", workSrc); err != nil {
		return err
	}
	return ctx.Run("make", "-C", workSrc, "install", "DESTDIR="+ctx.Output())
}

var _ build.Pkg = (*S6Pkg)(nil)
