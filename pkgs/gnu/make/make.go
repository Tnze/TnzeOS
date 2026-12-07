package make

import (
	"fmt"
	"path/filepath"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/build/source"
)

const Version = "4.4.1"

// https://ftp.gnu.org/gnu/make/make-4.4.1.tar.lz

// configureArgs pins the C language version: make 4.4.1's bundled gnulib
// declares `extern char *getenv ();`, which C23 interprets as taking no
// arguments and therefore conflicts with the system prototype.
var configureArgs = []string{"--prefix=/usr", "--with-sysroot=/sysroot", "CFLAGS=-std=gnu17"}

// MakePkg builds GNU make.
type MakePkg struct {
	Source build.Pkg `dep-type:"input"`

	Bash      build.Pkg `dep-type:"build" dep-name:"bash"`
	BinUtils  build.Pkg `dep-type:"build" dep-name:"binutils"`
	CoreUtils build.Pkg `dep-type:"build" dep-name:"coreutils"`
	DiffUtils build.Pkg `dep-type:"build" dep-name:"diffutils"`
	FindUtils build.Pkg `dep-type:"build" dep-name:"findutils"`
	UtilLinux build.Pkg `dep-type:"build" dep-name:"util-linux"`

	GAwk build.Pkg `dep-type:"build" dep-name:"gawk"`
	Grep build.Pkg `dep-type:"build" dep-name:"grep"`
	Sed  build.Pkg `dep-type:"build" dep-name:"sed"`

	CC   build.CCPkg `dep-type:"build" dep-name:"gcc|clang"`
	Make build.Pkg   `dep-type:"build" dep-name:"make"`

	LibC build.Pkg `dep-type:"runtime" dep-name:"glibc|musl"`
}

func FromSource(hostPkgs, targetPkgs build.PkgProvider, sourceManager *source.SourceManager) (*MakePkg, error) {
	source, err := sourceManager.Fetch("make")
	if err != nil {
		return nil, fmt.Errorf("failed to fetch source code for make: %w", err)
	}

	var pkg MakePkg
	pkg.Source = source

	if err := build.FillDeps(hostPkgs, targetPkgs, &pkg); err != nil {
		return nil, fmt.Errorf("failed to fill dependencies for make: %w", err)
	}
	return &pkg, nil
}

// Descriptor implements [build.Pkg].
func (p *MakePkg) Descriptor() *build.PkgDesc {
	return build.Descriptor("make", p.Source.Descriptor().Version, build.CategoryDefault, p)
}

// Evaluate implements [build.Pkg].
func (p *MakePkg) Evaluate(ctx build.BuildContext) error {
	src, err := ctx.Input(build.OutputPath(p.Source))
	if err != nil {
		return err
	}

	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	ctx.SetEnv("LD_LIBRARY_PATH", "/usr/lib64:/usr/lib")
	ctx.SetEnv("MAKEFLAGS", "--jobserver-auth=fifo:"+ctx.JobServer())

	args := append([]string{filepath.Join(src, "configure")}, configureArgs...)
	args = append(args, "CC="+p.CC.CC())
	if err := ctx.Run(args...); err != nil {
		return err
	}
	if err := ctx.Run("make"); err != nil {
		return err
	}
	return ctx.Run("make", "install", "DESTDIR="+ctx.Output())
}

var _ build.Pkg = (*MakePkg)(nil)
