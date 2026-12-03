package mpfr

import (
	"path/filepath"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/pkgs/autoconf"
	"github.com/Tnze/TnzeOS/pkgs/source"
)

const Version = "4.2.2"

// https://www.mpfr.org/mpfr-current/mpfr-4.2.2.tar.xz

type MPFRPkg struct {
	Source  *source.SourcePkg `dep-type:"input"`
	Base    build.Pkg         `dep-type:"build" dep-name:"base"`
	Sysroot build.Pkg         `dep-type:"sysroot" dep-name:"sysroot"`
	// GMP is mounted in the sysroot so the target compiler can find it in a
	// cross build. Native builds read it from the same place.
	GMP build.Pkg `dep-type:"sysroot" dep-name:"gmp"`

	Target string
	Build  string
}

func (m *MPFRPkg) args() []string {
	return append([]string{"--prefix=/usr", "--with-gmp=/sysroot/usr"}, autoconf.CrossArgs(m.Target, m.Build)...)
}

// Descriptor implements [build.Pkg].
func (m *MPFRPkg) Descriptor() *build.PkgDesc {
	desc := build.Descriptor(m.Source.Name, m.Source.Version, build.CategoryDefault, m)
	desc.Config = autoconf.Config(m.args(), nil)
	if m.Target != "" {
		desc.Config += "\x00no-libtool-archives"
	}
	return desc
}

// Evaluate implements [build.Pkg].
func (m *MPFRPkg) Evaluate(ctx build.BuildContext) error {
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

var _ build.Pkg = (*MPFRPkg)(nil)
