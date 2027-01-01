package skarnet

import (
	"path/filepath"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/pkgs/source"
)

// https://skarnet.org/software/skalibs/skalibs-2.16.0.0.tar.gz

var skalibsConfigureArgs = []string{"--prefix=/usr"}

// crossSysdeps are the runtime sysdeps that skalibs cannot autodetect when
// cross-compiling. The values describe a modern Linux target.
var skalibsCrossSysdeps = []string{
	"--with-sysdep-devurandom=yes",
	"--with-sysdep-posixspawnearlyreturn=no",
	"--with-sysdep-procselfexe=/proc/self/exe",
	"--with-sysdep-selectinfinite=yes",
}

// SkalibsPkg builds skalibs, the C library used by the skarnet.org software.
type SkalibsPkg struct {
	Source *source.SourcePkg
	Base   build.Pkg

	// CC and TargetBinUtils are the compiler and binutils used to build. Set
	// them explicitly, also for a native build.
	CC             build.Pkg
	TargetBinUtils build.Pkg
	// LibC and KernelHeaders provide the target sysroot for cross builds.
	LibC          build.Pkg
	KernelHeaders build.Pkg

	// Target is the GNU triplet of the target for cross builds. Empty means a
	// native build.
	Target string
	// PkgName overrides the package name used in the output path.
	PkgName string
}

// args returns the configure arguments for the selected build mode.
func (p *SkalibsPkg) args() []string {
	args := append([]string{}, skalibsConfigureArgs...)
	if p.Target != "" {
		args = append(args, skalibsCrossSysdeps...)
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
	ctx.InstallBuild(p.Base)
	ctx.InstallBuild(p.CC)
	ctx.InstallBuild(p.TargetBinUtils)
	ctx.InstallSysroot(p.LibC)
	ctx.InstallSysroot(p.KernelHeaders)

	src, err := ctx.WritableInputPkg(p.Source, "source")
	if err != nil {
		return err
	}

	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	ctx.SetEnv("MAKEFLAGS", "--jobserver-auth=fifo:"+ctx.JobServer())
	args := append([]string{filepath.Join(src, "configure")}, p.args()...)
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

var _ build.Pkg = (*SkalibsPkg)(nil)
