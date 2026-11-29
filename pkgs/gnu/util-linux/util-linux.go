package utillinux

import (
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

// UtilLinuxPkg builds libuuid from util-linux for the host platform.
type UtilLinuxPkg struct {
	Source *source.SourcePkg `dep-type:"input"`
	Base   build.Pkg         `dep-type:"build" dep-name:"base"`
}

// Descriptor implements [build.Pkg].
func (p *UtilLinuxPkg) Descriptor() *build.PkgDesc {
	desc := build.Descriptor("util-linux", p.Source.Version, build.CategoryDefault, p)
	desc.Config = autoconf.Config(configureArgs, nil)
	return desc
}

// Evaluate implements [build.Pkg].
func (p *UtilLinuxPkg) Evaluate(ctx build.BuildContext) error {
	return autoconf.Build(ctx, p.Source, configureArgs, nil)
}

var _ build.Pkg = (*UtilLinuxPkg)(nil)
