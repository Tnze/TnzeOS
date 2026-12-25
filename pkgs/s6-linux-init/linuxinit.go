package s6linuxinit

import (
	"path/filepath"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/pkgs/autoconf"
	"github.com/Tnze/TnzeOS/pkgs/source"
)

// https://skarnet.org/software/s6-linux-init/s6-linux-init-1.2.0.2.tar.gz

var configureArgs = []string{
	"--prefix=/usr",
	"--sysconfdir=/etc",
	"--skeldir=/etc/s6-linux-init/skel",
	"--with-include=/sysroot/usr/include",
	"--with-lib=/sysroot/usr/lib",
	"--with-sysdeps=/sysroot/usr/lib/skalibs/sysdeps",
}

// S6LinuxInitPkg builds s6-linux-init, the s6-based init for Linux.
type S6LinuxInitPkg struct {
	Source *source.SourcePkg `dep-type:"input"`
	Base   build.Pkg         `dep-type:"build" dep-name:"base"`

	// Skalibs, Execline and S6 provide the headers, static libraries and
	// runtime programs used by s6-linux-init and its init scripts.
	Skalibs  build.Pkg `dep-type:"sysroot,runtime" dep-name:"skalibs"`
	Execline build.Pkg `dep-type:"sysroot,runtime" dep-name:"execline"`
	S6       build.Pkg `dep-type:"sysroot,runtime" dep-name:"s6"`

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
	ctx.InstallBuild(p.Base)
	ctx.InstallSysroot(p.Skalibs)
	ctx.InstallSysroot(p.Execline)
	ctx.InstallSysroot(p.S6)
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

var _ build.Pkg = (*S6LinuxInitPkg)(nil)
