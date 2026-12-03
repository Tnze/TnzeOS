package binutils

import (
	"path/filepath"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/pkgs/autoconf"
	"github.com/Tnze/TnzeOS/pkgs/source"
)

const Version = "2.47"

type BinutilsPkg struct {
	Source  *source.SourcePkg `dep-type:"input"`
	Base    build.Pkg         `dep-type:"build" dep-name:"base"`
	Sysroot build.Pkg         `dep-type:"sysroot" dep-name:"sysroot"`

	// Target is the GNU triplet binutils target. Empty means native.
	Target string
	// Host is the GNU triplet of the machine the produced tools run on. Empty
	// means the build machine, which is the normal cross case: the tools run on
	// the build host and target Target. Set it together with Build to build
	// binutils that run on another machine (a Canadian cross).
	Host string
	// Build is the GNU triplet of the build machine, used when Host is set.
	Build string
	// Name overrides the package name used in the output path.
	Name string
}

// args returns the configure arguments. Host selects the machine binutils run
// on; Target selects what they assemble and link for.
func (p *BinutilsPkg) args() []string {
	args := []string{
		"--prefix=/usr",
		"--disable-multilib",
		"--disable-nls",
		"--disable-werror",
	}
	if p.Target != "" {
		args = append(args, "--target="+p.Target)
	}
	args = append(args, autoconf.CrossArgs(p.Host, p.Build)...)
	return args
}

// Descriptor implements [build.Pkg].
func (p *BinutilsPkg) Descriptor() *build.PkgDesc {
	name := p.Name
	if name == "" {
		name = "binutils"
	}
	desc := build.Descriptor(name, p.Source.Version, build.CategoryDefault, p)
	desc.Config = p.Target + " " + p.Host + " " + p.Build
	return desc
}

// Evaluate implements [build.Pkg].
func (p *BinutilsPkg) Evaluate(ctx build.BuildContext) error {
	src, err := p.Source.Input(ctx)
	if err != nil {
		return err
	}
	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	ctx.SetEnv("LD_LIBRARY_PATH", "/usr/lib64:/usr/lib")
	ctx.SetEnv("MAKEFLAGS", "--jobserver-auth=fifo:"+ctx.JobServer())

	args := append([]string{filepath.Join(src, "configure")}, p.args()...)
	if err := ctx.Run(args...); err != nil {
		return err
	}
	if err := ctx.Run("make"); err != nil {
		return err
	}
	return ctx.Run("make", "install", "DESTDIR="+ctx.Output())
}

var _ build.Pkg = (*BinutilsPkg)(nil)
