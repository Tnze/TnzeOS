package utillinux

import (
	"fmt"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/pkgs/autoconf"
	"github.com/Tnze/TnzeOS/pkgs/source"
)

const Version = "2.42.4"

// https://mirrors.edge.kernel.org/pub/linux/utils/util-linux/v2.42/util-linux-2.42.4.tar.xz

var configureArgs = []string{
	"--prefix=/usr",
	"--libdir=/usr/lib",
	"--bindir=/usr/bin",
	"--sbindir=/usr/sbin",
	"--disable-all-programs",
	"--enable-libuuid",
}

// UtilLinuxPkg builds libuuid from util-linux.
type UtilLinuxPkg struct {
	Source  *source.SourcePkg `dep-type:"input"`
	Base    build.Pkg         `dep-type:"build" dep-name:"base"`
	Sysroot build.Pkg         `dep-type:"sysroot" dep-name:"sysroot"`

	Target string
	Build  string
}

func (p *UtilLinuxPkg) args() []string {
	return append(append([]string{}, configureArgs...), autoconf.CrossArgs(p.Target, p.Build)...)
}

// Descriptor implements [build.Pkg].
func (p *UtilLinuxPkg) Descriptor() *build.PkgDesc {
	desc := build.Descriptor("util-linux", p.Source.Version, build.CategoryDefault, p)
	desc.Config = autoconf.Config(p.args(), nil)
	return desc
}

// Evaluate implements [build.Pkg].
func (p *UtilLinuxPkg) Evaluate(ctx build.BuildContext) error {
	return autoconf.Build(ctx, p.Source, p.args(), nil)
}

var _ build.Pkg = (*UtilLinuxPkg)(nil)

// rootfsConfigureArgs builds only the small set of programs a minimal rootfs
// needs. --disable-all-programs turns everything off, and the explicit
// --enable flags turn back on the required programs and the libraries they
// depend on.
var rootfsConfigureArgs = []string{
	"--prefix=/usr",
	"--bindir=/usr/bin",
	"--sbindir=/usr/sbin",
	"--libdir=/usr/lib",
	"--disable-all-programs",
	"--enable-libblkid",
	"--enable-libmount",
	"--enable-mount",
	"--enable-agetty",
	"--disable-nls",
	"--without-python",
	"--disable-pylibmount",
	"--disable-bash-completion",
	"--disable-asciidoc",
	"--disable-liblastlog2",
	// The executor drops all capabilities, so skip the chown/setuid install
	// hooks. The image packer normalizes ownership to root instead.
	"--disable-makeinstall-chown",
	"--disable-makeinstall-setuid",
}

// RootfsPkg builds the util-linux programs needed by a bootable rootfs: the
// mount and umount frontends (with libmount/libblkid) and agetty for console
// access. It cross compiles when Target is set.
type RootfsPkg struct {
	Source *source.SourcePkg `dep-type:"input"`
	Base   build.Pkg         `dep-type:"build" dep-name:"base"`

	// CC is the (cross) compiler that produces the target binaries.
	CC build.Pkg `dep-type:"build"`
	// TargetBinUtils provides the target assembler and linker.
	TargetBinUtils build.Pkg `dep-type:"build"`
	// BuildCC is the host compiler used for build-time helper programs. It is
	// required when Build differs from Target, because the base bundle only
	// provides the cross compiler. Leave it nil for a native build.
	BuildCC build.Pkg `dep-type:"build"`
	// LibC is needed both for compiling and at runtime.
	LibC          build.Pkg `dep-type:"sysroot,runtime"`
	KernelHeaders build.Pkg `dep-type:"sysroot"`

	// Target is the GNU triplet of the produced binaries.
	Target string
	// Build is the GNU triplet of the build machine. Set it when cross
	// compiling so that configure selects the BUILD_CC path.
	Build string
	// Name overrides the package name used in the output path.
	Name string
}

func (p *RootfsPkg) args() []string {
	args := append([]string{}, rootfsConfigureArgs...)
	if p.Target != "" {
		args = append(args, "--host="+p.Target, "CC="+p.Target+"-gcc")
	}
	if p.Build != "" {
		args = append(args, "--build="+p.Build)
	}
	if p.Build != "" && p.Build != p.Target {
		args = append(args, "BUILD_CC=gcc")
	}
	return args
}

// Descriptor implements [build.Pkg].
func (p *RootfsPkg) Descriptor() *build.PkgDesc {
	name := p.Name
	if name == "" {
		name = "util-linux-rootfs"
	}
	desc := build.Descriptor(name, p.Source.Version, build.CategoryDefault, p)
	desc.Config = autoconf.Config(p.args(), nil)
	return desc
}

// Evaluate implements [build.Pkg].
func (p *RootfsPkg) Evaluate(ctx build.BuildContext) error {
	if p.Build != "" && p.Build != p.Target && p.BuildCC == nil {
		return fmt.Errorf("util-linux: Build is %q and Target is %q but BuildCC is not set", p.Build, p.Target)
	}
	return autoconf.Build(ctx, p.Source, p.args(), nil)
}

var _ build.Pkg = (*RootfsPkg)(nil)
