package rsync

import (
	"errors"
	"fmt"
	"path/filepath"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/build/source"
	"github.com/Tnze/TnzeOS/pkgs/gnu"
)

type RsyncPkg struct {
	Source build.Pkg

	Bash      build.Pkg
	BinUtils  build.Pkg
	CoreUtils build.Pkg
	DiffUtils build.Pkg
	FindUtils build.Pkg
	UtilLinux build.Pkg

	GAwk build.Pkg
	Grep build.Pkg
	Sed  build.Pkg

	CC   build.Toolchain
	Make build.Pkg

	LibC build.Pkg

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
	if err := build.SelectToolchain(&pkg.CC, hostPkgs, triplets.Build); err != nil {
		return nil, fmt.Errorf("failed to select build toolchain for rsync: %w", err)
	}

	if err := errors.Join(
		build.Assign(&pkg.Bash, hostPkgs, "bash"),
		build.Assign(&pkg.BinUtils, hostPkgs, "binutils"),
		build.Assign(&pkg.CoreUtils, hostPkgs, "coreutils"),
		build.Assign(&pkg.DiffUtils, hostPkgs, "diffutils"),
		build.Assign(&pkg.FindUtils, hostPkgs, "findutils"),
		build.Assign(&pkg.UtilLinux, hostPkgs, "util-linux"),
		build.Assign(&pkg.GAwk, hostPkgs, "gawk"),
		build.Assign(&pkg.Grep, hostPkgs, "grep"),
		build.Assign(&pkg.Sed, hostPkgs, "sed"),
		build.Assign(&pkg.Make, hostPkgs, "make"),
		build.Assign(&pkg.LibC, targetPkgs, "glibc|musl"),
	); err != nil {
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
