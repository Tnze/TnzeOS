package gzip

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/build/source"
	"github.com/Tnze/TnzeOS/pkgs/gnu"
)

// https://ftp.gnu.org/gnu/gzip/gzip-1.15.tar.xz

// GzipPkg builds GNU gzip.
type GzipPkg struct {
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

	CC     build.Toolchain
	HostCC build.Toolchain
	Make   build.Pkg

	LibC build.Pkg

	PlatformTriplets gnu.PlatformTriplets
}

func FromSource(hostPkgs, targetPkgs build.PkgProvider, sourceManager *source.SourceManager, triplets gnu.PlatformTriplets) (*GzipPkg, error) {
	source, err := sourceManager.Fetch("gzip")
	if err != nil {
		return nil, fmt.Errorf("failed to fetch source code for gzip: %w", err)
	}

	var pkg GzipPkg
	pkg.Source = source
	pkg.PlatformTriplets = triplets

	if pkg.CC, err = build.SelectToolchain(hostPkgs, triplets.Host); err != nil {
		return nil, fmt.Errorf("failed to select C toolchain for gzip: %w", err)
	}
	if pkg.HostCC, err = build.SelectToolchain(hostPkgs, triplets.Build); err != nil {
		return nil, fmt.Errorf("failed to select build toolchain for gzip: %w", err)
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
		return nil, fmt.Errorf("failed to fill dependencies for gzip: %w", err)
	}
	return &pkg, nil
}

// Name implements [build.Pkg].
func (p *GzipPkg) Name() string { return "gzip" }

// Version implements [build.Pkg].
func (p *GzipPkg) Version() string { return p.Source.Version() }

// Category implements [build.Pkg].
func (p *GzipPkg) Category() build.PkgCategory { return build.CategoryDefault }

// Evaluate implements [build.Pkg].
func (p *GzipPkg) Evaluate(ctx build.BuildContext) error {
	ctx.InstallBuild(p.Bash)
	ctx.InstallBuild(p.BinUtils)
	ctx.InstallBuild(p.CoreUtils)
	ctx.InstallBuild(p.DiffUtils)
	ctx.InstallBuild(p.FindUtils)
	ctx.InstallBuild(p.UtilLinux)
	ctx.InstallBuild(p.GAwk)
	ctx.InstallBuild(p.Grep)
	ctx.InstallBuild(p.Sed)
	if p.CC.ToolchainBundle != nil {
		ctx.InstallBuild(p.CC)
	}
	if p.HostCC.ToolchainBundle != nil {
		ctx.InstallBuild(p.HostCC)
	}
	ctx.InstallBuild(p.Make)
	ctx.InstallSysroot(p.LibC)
	if p.PlatformTriplets.HostRunnable() {
		ctx.InstallBuild(p.LibC)
	}

	src, err := ctx.InputPkg(p.Source, "source")
	if err != nil {
		return err
	}

	// gzip.h defines the `head` macro (the hash head pointer, see deflate.c)
	// before gzip.c includes <signal.h>. On aarch64, glibc's <signal.h>
	// pulls in the kernel's <asm/sigcontext.h>, which declares
	// `struct _aarch64_ctx head;` ten times: the macro expands inside those
	// struct declarations and breaks the build. The source tree is mounted
	// read-only, so copy it into the workdir and move the <signal.h> include
	// ahead of "gzip.h", so the kernel headers are processed before the
	// macro is defined.
	workSrc := filepath.Join(ctx.WorkDir(), "gzip-src")
	if err := ctx.Run("copy-src", "cp", "-a", src, workSrc); err != nil {
		return err
	}
	gzipC := filepath.Join(workSrc, "gzip.c")
	if err := ctx.Run("patch-remove-signal", "sed", "-i", `/#include <signal\.h>/d`, gzipC); err != nil {
		return err
	}
	if err := ctx.Run("patch-move-signal", "sed", "-i", `0,/#include "gzip\.h"/s//#include <signal.h>\n&/`, gzipC); err != nil {
		return err
	}

	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	ctx.SetEnv("MAKEFLAGS", "--jobserver-auth=fifo:"+ctx.JobServer())
	ctx.SetEnv("CFLAGS", strings.Join(slices.Concat(p.CC.CFLAGS, []string{"--sysroot=/sysroot", "-std=c99"}), " "))
	ctx.SetEnv("CXXFLAGS", strings.Join(slices.Concat(p.CC.CXXFLAGS, []string{"--sysroot=/sysroot"}), " "))
	ctx.SetEnv("LDFLAGS", strings.Join(slices.Concat(p.CC.LDFLAGS, []string{"--sysroot=/sysroot"}), " "))
	if s := strings.Join(p.HostCC.CFLAGS, " "); s != "" {
		ctx.SetEnv("CFLAGS_FOR_BUILD", s)
	}
	if s := strings.Join(p.HostCC.LDFLAGS, " "); s != "" {
		ctx.SetEnv("LDFLAGS_FOR_BUILD", s)
	}

	cmdline := []string{
		filepath.Join(workSrc, "configure"),
		"--prefix=/usr",
		p.PlatformTriplets.BuildArg(),
		p.PlatformTriplets.HostArg(),
		"CC=" + p.CC.CC,
		"CC_FOR_BUILD=" + p.HostCC.CC,
	}
	if err := ctx.Run("configure", cmdline...); err != nil {
		return err
	}
	if err := ctx.Run("make", "make"); err != nil {
		return err
	}
	return ctx.Run("make-install", "make", "install", "DESTDIR="+ctx.Output())
}

var _ build.Pkg = (*GzipPkg)(nil)
