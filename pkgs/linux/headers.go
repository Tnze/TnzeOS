package linux

import (
	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/pkgs/source"
)

const Version = "7.3.1"

// HeaderPkg installs the userspace view of the kernel headers, e.g. for glibc.
type HeaderPkg struct {
	Source *source.SourcePkg `dep-type:"input"`

	Bash build.Pkg `dep-type:"build" dep-name:"bash"`
	GAwk build.Pkg `dep-type:"build" dep-name:"gawk"`
	Grep build.Pkg `dep-type:"build" dep-name:"grep"`
	Sed  build.Pkg `dep-type:"build" dep-name:"sed"`

	CoreUtils build.Pkg `dep-type:"build" dep-name:"coreutils"`
	DiffUtils build.Pkg `dep-type:"build" dep-name:"diffutils"`
	FindUtils build.Pkg `dep-type:"build" dep-name:"findutils"`
	Rsync     build.Pkg `dep-type:"build" dep-name:"rsync"`
	Make      build.Pkg `dep-type:"build" dep-name:"make"`

	Arch string
}

func FromSource(hostPkgs build.PkgProvider, source *source.SourcePkg) (*HeaderPkg, error) {
	var pkg HeaderPkg
	pkg.Source = source

	if err := build.FillDeps(hostPkgs, nil, &pkg); err != nil {
		return nil, err
	}

	return &pkg, nil
}

// Descriptor implements [build.Pkg].
func (h *HeaderPkg) Descriptor() *build.PkgDesc {
	desc := build.Descriptor("linux-headers", h.Source.Version, build.CategoryDefault, h)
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
		"INSTALL_HDR_PATH="+ctx.Output(),
		"headers_install",
	)
}

var _ build.Pkg = (*HeaderPkg)(nil)
