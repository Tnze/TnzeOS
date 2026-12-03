package mpc

import (
	"path/filepath"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/pkgs/autoconf"
	"github.com/Tnze/TnzeOS/pkgs/source"
)

const Version = "1.4.0"

// https://www.multiprecision.org/downloads/mpc-1.4.0.tar.xz

type MPCPkg struct {
	Source  *source.SourcePkg `dep-type:"input"`
	Base    build.Pkg         `dep-type:"build" dep-name:"base"`
	Sysroot build.Pkg         `dep-type:"sysroot" dep-name:"sysroot"`
	// GMP and MPFR are mounted in the sysroot so the target compiler can find
	// them in a cross build. Native builds read them from the same place.
	GMP  build.Pkg `dep-type:"sysroot" dep-name:"gmp"`
	MPFR build.Pkg `dep-type:"sysroot" dep-name:"mpfr"`

	Target string
	Build  string
}

func (m *MPCPkg) args() []string {
	return append([]string{"--prefix=/usr", "--with-gmp=/sysroot/usr", "--with-mpfr=/sysroot/usr"}, autoconf.CrossArgs(m.Target, m.Build)...)
}

// Descriptor implements [build.Pkg].
func (m *MPCPkg) Descriptor() *build.PkgDesc {
	desc := build.Descriptor(m.Source.Name, m.Source.Version, build.CategoryDefault, m)
	desc.Config = autoconf.Config(m.args(), nil)
	if m.Target != "" {
		desc.Config += "\x00no-libtool-archives"
	}
	return desc
}

// Evaluate implements [build.Pkg].
func (m *MPCPkg) Evaluate(ctx build.BuildContext) error {
	src, err := m.Source.Input(ctx)
	if err != nil {
		return err
	}
	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	ctx.SetEnv("LD_LIBRARY_PATH", "/usr/lib64:/usr/lib")
	ctx.SetEnv("MAKEFLAGS", "--jobserver-auth=fifo:"+ctx.JobServer())

	// Configuration
	if err := ctx.Run(append([]string{filepath.Join(src, "configure")}, m.args()...)...); err != nil {
		return err
	}

	// Build
	if err := ctx.Run("make"); err != nil {
		return err
	}

	// Install
	if err := ctx.Run("make", "install", "DESTDIR="+ctx.Output()); err != nil {
		return err
	}
	if m.Target != "" {
		return autoconf.RemoveLibtoolArchives(ctx)
	}
	return nil
}

var _ build.Pkg = (*MPCPkg)(nil)
