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
	Base   build.Pkg         `dep-type:"build" dep-name:"base"`

	// Rsync is used by the kernel's headers_install target.
	Rsync build.Pkg `dep-type:"build" dep-name:"rsync"`

	// Arch is the kernel arch name, for example "arm64".
	Arch string
	// Prefix is the install prefix below the package output. It defaults to
	// /usr. Use a different prefix to keep the headers out of the glibc
	// include directory, for example /usr/musl for a musl toolchain.
	Prefix string
	// Name overrides the package name used in the output path.
	Name string
}

func (h *HeaderPkg) prefix() string {
	if h.Prefix == "" {
		return "/usr"
	}
	return h.Prefix
}

// Descriptor implements [build.Pkg].
func (h *HeaderPkg) Descriptor() *build.PkgDesc {
	name := h.Name
	if name == "" {
		name = "linux-headers"
	}
	desc := build.Descriptor(name, h.Source.Version, build.CategoryDefault, h)
	desc.Config = h.Arch
	if h.prefix() != "/usr" {
		desc.Config += "\x00" + h.prefix()
	}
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
		"INSTALL_HDR_PATH="+filepath.Join(ctx.Output(), h.prefix()),
		"headers_install",
	)
}

var _ build.Pkg = (*HeaderPkg)(nil)
