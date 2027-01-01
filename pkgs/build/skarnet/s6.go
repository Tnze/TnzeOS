package skarnet

import (
	"path/filepath"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/pkgs/source"
)

// https://skarnet.org/software/s6/s6-2.15.1.1.tar.gz

var s6ConfigureArgs = []string{
	"--prefix=/usr",
	"--with-include=/sysroot/usr/include",
	"--with-lib=/sysroot/usr/lib",
	"--with-sysdeps=/sysroot/usr/lib/skalibs/sysdeps",
}

// S6Pkg builds s6, the process supervision suite.
type S6Pkg struct {
	Source *source.SourcePkg
	Base   build.Pkg

	Skalibs  build.Pkg
	Execline build.Pkg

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

	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	ctx.SetEnv("MAKEFLAGS", "--jobserver-auth=fifo:"+ctx.JobServer())
	args := append([]string{filepath.Join(src, "configure")}, s6ConfigureArgs...)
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
