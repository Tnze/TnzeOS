package skarnet

import (
	"path/filepath"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/pkgs/source"
)

// https://skarnet.org/software/s6-linux-init/s6-linux-init-1.2.0.2.tar.gz

var s6LinuxInitConfigureArgs = []string{
	"--prefix=/usr",
	"--sysconfdir=/etc",
	"--skeldir=/etc/s6-linux-init/skel",
	"--with-include=/sysroot/usr/include",
	"--with-lib=/sysroot/usr/lib",
	"--with-sysdeps=/sysroot/usr/lib/skalibs/sysdeps",
}

// S6LinuxInitPkg builds s6-linux-init, the s6-based init for Linux.
type S6LinuxInitPkg struct {
	Source *source.SourcePkg
	Base   build.Pkg

	// Skalibs, Execline and S6 provide the headers, static libraries and
	// runtime programs used by s6-linux-init and its init scripts.
	Skalibs  build.Pkg
	Execline build.Pkg
	S6       build.Pkg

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

	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	ctx.SetEnv("MAKEFLAGS", "--jobserver-auth=fifo:"+ctx.JobServer())

	args := append([]string{filepath.Join(src, "configure")}, s6LinuxInitConfigureArgs...)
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
