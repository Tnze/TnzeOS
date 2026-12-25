package rsync

import (
	"fmt"
	"path/filepath"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/build/source"
	"github.com/Tnze/TnzeOS/pkgs/gnu"
)

type RsyncPkg struct {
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

	CC   build.Toolchain `dep-type:"build"`
	Make build.Pkg       `dep-type:"build" dep-name:"make"`

	LibC build.Pkg `dep-type:"runtime" dep-name:"glibc|musl"`

	PlatformTriplets gnu.PlatformTriplets
}

func FromSource(hostPkgs, targetPkgs build.PkgProvider, sourceManager *source.SourceManager, triplets gnu.PlatformTriplets) (*RsyncPkg, error) {
	source, err := sourceManager.Fetch("rsync")
	if err != nil {
		return nil, fmt.Errorf("rsync source not found: %w", err)
	}

	var pkg RsyncPkg
	pkg.Source = source
	pkg.PlatformTriplets = triplets

	// rsync is a host tool used while building linux-headers, so select the
	// toolchain that runs on the build machine.
	if pkg.CC, err = build.SelectToolchain(hostPkgs, triplets.Build); err != nil {
		return nil, fmt.Errorf("failed to select build toolchain for rsync: %w", err)
	}

	if err := build.FillDeps(hostPkgs, targetPkgs, &pkg); err != nil {
		return nil, fmt.Errorf("failed to fill depends for rsync: %w", err)
	}
	return &pkg, nil
}

// Name implements [build.Pkg].
func (r *RsyncPkg) Name() string { return "rsync" }

// Version implements [build.Pkg].
func (r *RsyncPkg) Version() string { return r.Source.Version() }

// Category implements [build.Pkg].
func (r *RsyncPkg) Category() build.PkgCategory { return build.CategoryDefault }

// Evaluate implements [build.Pkg].
func (r *RsyncPkg) Evaluate(ctx build.BuildContext) error {
	ctx.InstallBuild(r.Bash)
	ctx.InstallBuild(r.BinUtils)
	ctx.InstallBuild(r.CoreUtils)
	ctx.InstallBuild(r.DiffUtils)
	ctx.InstallBuild(r.FindUtils)
	ctx.InstallBuild(r.UtilLinux)
	ctx.InstallBuild(r.GAwk)
	ctx.InstallBuild(r.Grep)
	ctx.InstallBuild(r.Sed)
	ctx.InstallBuild(r.CC)
	ctx.InstallBuild(r.Make)
	ctx.InstallSysroot(r.LibC)
	if r.PlatformTriplets.HostRunnable() {
		ctx.InstallBuild(r.LibC)
	}

	src, err := ctx.InputPkg(r.Source, "source")
	if err != nil {
		return err
	}
	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	ctx.SetEnv("MAKEFLAGS", "--jobserver-auth=fifo:"+ctx.JobServer())

	cmds := []string{
		filepath.Join(src, "configure"),
		"--prefix=/usr",
		"--with-sysroot=/sysroot",
		"--disable-openssl",
		"--disable-xxhash",
		"--disable-zstd",
		"--disable-lz4",
		"--disable-idn",
		"CC=" + r.CC.CC,
	}

	if err := ctx.Run("configure", cmds...); err != nil {
		return err
	}
	if err := ctx.Run("make", "make"); err != nil {
		return err
	}
	return ctx.Run("make-install", "make", "install", "DESTDIR="+ctx.Output())
}

var _ build.Pkg = (*RsyncPkg)(nil)
