package binutils

import (
	"path/filepath"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/pkgs/source"
)

const Version = "2.47"

type BinutilsPkg struct {
	Source *source.SourcePkg `dep-type:"input"`

	Shell     build.Pkg `dep-type:"build" dep-name:"bash|sh"`
	CoreUtils build.Pkg `dep-type:"build" dep-name:"coreutils"`
	Sed       build.Pkg `dep-type:"build" dep-name:"sed"`
	Grep      build.Pkg `dep-type:"build" dep-name:"grep"`
	Awk       build.Pkg `dep-type:"build" dep-name:"gawk|awk"`
	M4        build.Pkg `dep-type:"build" dep-name:"m4"`
	DiffUtils build.Pkg `dep-type:"build" dep-name:"diffutils"`
	FindUtils build.Pkg `dep-type:"build" dep-name:"findutils"`
	Tar       build.Pkg `dep-type:"build" dep-name:"tar"`

	// CC and BinUtils are the host tools used to compile and link binutils
	// itself.
	CC       build.Pkg `dep-type:"build" dep-name:"gcc|cc"`
	BinUtils build.Pkg `dep-type:"build" dep-name:"binutils"`
	Make     build.Pkg `dep-type:"build" dep-name:"make"`

	// Target is the GNU triplet to build binutils for. Empty means native.
	Target string
	// Name overrides the package name used in the output path.
	Name string
}

// Descriptor implements [build.Pkg].
func (p *BinutilsPkg) Descriptor() *build.PkgDesc {
	name := p.Name
	if name == "" {
		name = "binutils"
	}
	desc := build.Descriptor(name, p.Source.Version, build.CategoryDefault, p)
	desc.Config = p.Target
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

	args := []string{
		filepath.Join(src, "configure"),
		"--prefix=/usr",
		"--disable-multilib",
		"--disable-nls",
		"--disable-werror",
	}
	if p.Target != "" {
		args = append(args, "--target="+p.Target)
	}

	if err := ctx.Run(args...); err != nil {
		return err
	}
	if err := ctx.Run("make"); err != nil {
		return err
	}
	return ctx.Run("make", "install", "DESTDIR="+ctx.Output())
}

var _ build.Pkg = (*BinutilsPkg)(nil)
