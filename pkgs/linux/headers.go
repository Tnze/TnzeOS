package linux

import (
	"path/filepath"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/pkgs/source"
)

const Version = "7.3.1"

// HeaderPkg installs the userspace view of the kernel headers, e.g. for glibc.
type HeaderPkg struct {
	Source *source.SourcePkg `dep-type:"input"`

	Shell     build.Pkg `dep-type:"build" dep-name:"bash|sh"`
	CoreUtils build.Pkg `dep-type:"build" dep-name:"coreutils"`
	Sed       build.Pkg `dep-type:"build" dep-name:"sed"`
	Grep      build.Pkg `dep-type:"build" dep-name:"grep"`
	Awk       build.Pkg `dep-type:"build" dep-name:"gawk|awk"`
	M4        build.Pkg `dep-type:"build" dep-name:"m4"`
	DiffUtils build.Pkg `dep-type:"build" dep-name:"diffutils"`
	FindUtils build.Pkg `dep-type:"build" dep-name:"findutils"`

	CC       build.Pkg `dep-type:"build" dep-name:"gcc|cc"`
	BinUtils build.Pkg `dep-type:"build" dep-name:"binutils"`
	Make     build.Pkg `dep-type:"build" dep-name:"make"`

	// Rsync is used by the kernel's headers_install target.
	Rsync build.Pkg `dep-type:"build" dep-name:"rsync"`

	// Arch is the kernel arch name, for example "arm64".
	Arch string
	// Name overrides the package name used in the output path.
	Name string
}

// Descriptor implements [build.Pkg].
func (h *HeaderPkg) Descriptor() *build.PkgDesc {
	name := h.Name
	if name == "" {
		name = "linux-headers"
	}
	desc := build.Descriptor(name, h.Source.Version, build.CategoryDefault, h)
	desc.Config = h.Arch
	return desc
}

// Evaluate implements [build.Pkg].
func (h *HeaderPkg) Evaluate(ctx build.BuildContext) error {
	src, err := h.Source.Input(ctx)
	if err != nil {
		return err
	}
	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	ctx.SetEnv("LD_LIBRARY_PATH", "/usr/lib64:/usr/lib")
	ctx.SetEnv("MAKEFLAGS", "--jobserver-auth=fifo:"+ctx.JobServer())

	return ctx.Run(
		"make",
		"-C", src,
		"ARCH="+h.Arch,
		"O=/build",
		"INSTALL_HDR_PATH="+filepath.Join(ctx.Output(), "usr"),
		"headers_install",
	)
}

var _ build.Pkg = (*HeaderPkg)(nil)
