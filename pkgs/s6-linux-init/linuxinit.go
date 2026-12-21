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
//
// s6-linux-init uses the skarnet.org build system, which builds in the source
// tree. The source is mounted read-only, so Evaluate copies it to a writable
// directory first.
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
	// Name overrides the package name used in the output path.
	Name string
}

// Descriptor implements [build.Pkg].
func (p *S6LinuxInitPkg) Descriptor() *build.PkgDesc {
	name := p.Name
	if name == "" {
		name = "s6-linux-init"
	}
	desc := build.Descriptor(name, p.Source.Version, build.CategoryDefault, p)
	// Target and Name are struct fields and are hashed automatically; only the
	// package-level configure flags need to be written by hand.
	autoconf.Config(desc.ExtraConfig, configureArgs, nil)
	return desc
}

// Evaluate implements [build.Pkg].
func (p *S6LinuxInitPkg) Evaluate(ctx build.BuildContext) error {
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

var _ build.Pkg = (*S6LinuxInitPkg)(nil)
