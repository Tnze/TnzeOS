package mpc

import (
	"path/filepath"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/pkgs/source"
)

const Version = "1.4.0"

// https://www.multiprecision.org/downloads/mpc-1.4.0.tar.xz

type MPCPkg struct {
	Source *source.SourcePkg `dep-type:"input"`

	Shell     build.Pkg `dep-type:"build" dep-name:"bash|sh"`
	CoreUtils build.Pkg `dep-type:"build" dep-name:"coreutils"`
	Sed       build.Pkg `dep-type:"build" dep-name:"sed"`
	Grep      build.Pkg `dep-type:"build" dep-name:"grep"`
	Awk       build.Pkg `dep-type:"build" dep-name:"gawk|awk"`
	M4        build.Pkg `dep-type:"build" dep-name:"m4"`
	DiffUtils build.Pkg `dep-type:"build" dep-name:"diffutils"`

	CC       build.Pkg `dep-type:"build" dep-name:"gcc|cc"`
	BinUtils build.Pkg `dep-type:"build" dep-name:"binutils"`
	Make     build.Pkg `dep-type:"build" dep-name:"make"`

	LibC         build.Pkg `dep-type:"runtime" dep-name:"glibc|musl"`
	LinuxHeaders build.Pkg `dep-type:"runtime" dep-name:"linux-headers"`
	GMP          build.Pkg `dep-type:"build" dep-name:"gmp"`
	MPFR         build.Pkg `dep-type:"build" dep-name:"mpfr"`
}

// Descriptor implements [build.Pkg].
func (m *MPCPkg) Descriptor() *build.PkgDesc {
	return build.Descriptor(m.Source.Name, m.Source.Version, build.CategoryDefault, m)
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
	if err := ctx.Run(
		filepath.Join(src, "configure"),
		"--prefix=/usr",
		"--with-gmp=/usr",
		"--with-mpfr=/usr",
	); err != nil {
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
	return nil
}

var _ build.Pkg = (*MPCPkg)(nil)
