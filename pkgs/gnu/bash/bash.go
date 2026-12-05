package bash

import (
	"fmt"
	"path/filepath"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/build/source"
)

const Version = "5.3"

// https://ftp.gnu.org/gnu/bash/bash-5.3.tar.gz

var configureArgs = []string{
	"--prefix=/usr",
	"--disable-nls",
	// Use the libc allocator. Bash's bundled malloc fails to initialize under
	// musl, because its configure does not detect malloc there.
	"--without-bash-malloc",
}

// BashPkg builds GNU bash.
type BashPkg struct {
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

	CC   build.Pkg `dep-type:"build" dep-name:"gcc|clang"`
	Make build.Pkg `dep-type:"build" dep-name:"make"`
}

func FromSource(hostPkgs, targetPkgs build.PkgProvider, sourceManager *source.SourceManager) (*BashPkg, error) {
	source, err := sourceManager.Fetch("bash")
	if err != nil {
		return nil, fmt.Errorf("failed to fetch source code for bash: %w", err)
	}

	var pkg BashPkg
	pkg.Source = source

	if err := build.FillDeps(hostPkgs, targetPkgs, &pkg); err != nil {
		return nil, fmt.Errorf("failed to fill dependencies for bash: %w", err)
	}
	return &pkg, nil
}

// Descriptor implements [build.Pkg].
func (b *BashPkg) Descriptor() *build.PkgDesc {
	return build.Descriptor("bash", b.Source.Descriptor().Version, build.CategoryDefault, b)
}

// Evaluate implements [build.Pkg].
func (b *BashPkg) Evaluate(ctx build.BuildContext) error {
	src, err := ctx.Input(build.OutputPath(b.Source))
	if err != nil {
		return err
	}

	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	ctx.SetEnv("LD_LIBRARY_PATH", "/usr/lib64:/usr/lib")
	ctx.SetEnv("MAKEFLAGS", "--jobserver-auth=fifo:"+ctx.JobServer())

	args := append([]string{filepath.Join(src, "configure")}, configureArgs...)
	if err := ctx.Run(args...); err != nil {
		return err
	}
	if err := ctx.Run("make"); err != nil {
		return err
	}
	if err := ctx.Run("make", "install", "DESTDIR="+ctx.Output()); err != nil {
		return err
	}

	// Provide the POSIX shell name alongside bash.
	return ctx.Run("ln", "-sfn", "bash", filepath.Join(ctx.Output(), "usr", "bin", "sh"))
}

var _ build.Pkg = (*BashPkg)(nil)
