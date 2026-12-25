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
	// PkgName overrides the package name used in the output path.
	PkgName string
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
	ctx.InstallBuild(p.Base)
	ctx.InstallSysroot(p.Skalibs)
	ctx.InstallSysroot(p.Execline)
	ctx.InstallBuild(p.CC)
	ctx.InstallBuild(p.TargetBinUtils)
	ctx.InstallSysroot(p.LibC)
	ctx.InstallSysroot(p.KernelHeaders)

	src, err := ctx.WritableInputPkg(p.Source, "source")
	if err != nil {
		return err
	}

	autoconf.Setup(ctx)
	args := append([]string{filepath.Join(src, "configure")}, configureArgs...)
	if p.Target != "" {
		args = append(args, "--host="+p.Target)
	}
	if err := ctx.Run("configure", args...); err != nil {
		return err
	}
	if err := ctx.Run("make", "make", "-C", src); err != nil {
		return err
	}
	return ctx.Run("make-install", "make", "-C", src, "install", "DESTDIR="+ctx.Output())
}

var _ build.Pkg = (*S6Pkg)(nil)
