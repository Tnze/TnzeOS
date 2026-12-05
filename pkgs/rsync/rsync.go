package rsync

import (
	"fmt"
	"path/filepath"

	"github.com/Tnze/TnzeOS/build"
	sm "github.com/Tnze/TnzeOS/build/source"
	"github.com/Tnze/TnzeOS/pkgs/source"
)

type RsyncPkg struct {
	Source *source.SourcePkg `dep-type:"input"`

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

func FromSource(hostPkgs build.PkgProvider, sourceManager *sm.SourceManager) (*RsyncPkg, error) {
	source, err := sourceManager.Fetch("rsync")
	if err != nil {
		return nil, fmt.Errorf("rsync source not found: %w", err)
	}

	var pkg RsyncPkg
	pkg.Source = source

	if err := build.FillDeps(hostPkgs, nil, &pkg); err != nil {
		return nil, fmt.Errorf("failed to fill depends for rsync: %w", err)
	}
	return &pkg, nil
}

// Descriptor implements [build.Pkg].
func (r *RsyncPkg) Descriptor() *build.PkgDesc {
	return build.Descriptor("rsync", r.Source.Version, build.CategoryDefault, r)
}

// Evaluate implements [build.Pkg].
func (r *RsyncPkg) Evaluate(ctx build.BuildContext) error {
	src, err := ctx.Input(build.OutputPath(r.Source))
	if err != nil {
		return err
	}
	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	ctx.SetEnv("LD_LIBRARY_PATH", "/usr/lib64:/usr/lib")
	ctx.SetEnv("MAKEFLAGS", "--jobserver-auth=fifo:"+ctx.JobServer())

	if err := ctx.Run(
		filepath.Join(src, "configure"),
		"--prefix=/usr",
		"--disable-openssl",
		"--disable-xxhash",
		"--disable-zstd",
		"--disable-lz4",
		"--disable-idn",
	); err != nil {
		return err
	}
	if err := ctx.Run("make"); err != nil {
		return err
	}
	return ctx.Run("make", "install", "DESTDIR="+ctx.Output())
}

var _ build.Pkg = (*RsyncPkg)(nil)
