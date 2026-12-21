package skalibs

import (
	"path/filepath"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/pkgs/autoconf"
	"github.com/Tnze/TnzeOS/pkgs/source"
)

// https://skarnet.org/software/skalibs/skalibs-2.16.0.0.tar.gz

var configureArgs = []string{"--prefix=/usr"}

// crossSysdeps are the runtime sysdeps that skalibs cannot autodetect when
// cross-compiling. The values describe a modern Linux target.
var crossSysdeps = []string{
	"--with-sysdep-devurandom=yes",
	"--with-sysdep-posixspawnearlyreturn=no",
	"--with-sysdep-procselfexe=/proc/self/exe",
	"--with-sysdep-selectinfinite=yes",
}

// SkalibsPkg builds skalibs, the C library used by the skarnet.org software.
type SkalibsPkg struct {
	Source *source.SourcePkg `dep-type:"input"`
	Base   build.Pkg         `dep-type:"build" dep-name:"base"`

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

// args returns the configure arguments for the selected build mode.
func (p *SkalibsPkg) args() []string {
	args := append([]string{}, configureArgs...)
	if p.Target != "" {
		args = append(args, crossSysdeps...)
	}
	return args
}

// Descriptor implements [build.Pkg].
func (p *SkalibsPkg) Descriptor() *build.PkgDesc {
	name := p.Name
	if name == "" {
		name = "skalibs"
	}
	desc := build.Descriptor(name, p.Source.Version, build.CategoryDefault, p)
	// Target is a struct field and is hashed automatically; p.args() adds the
	// cross sysdeps selected by Target, which the reflection cannot see, so
	// the resolved arguments are hashed by hand.
	autoconf.Config(desc.ExtraConfig, p.args(), nil)
	return desc
}

// Evaluate implements [build.Pkg].
func (p *SkalibsPkg) Evaluate(ctx build.BuildContext) error {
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
	args := append([]string{filepath.Join(workSrc, "configure")}, p.args()...)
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

var _ build.Pkg = (*SkalibsPkg)(nil)
