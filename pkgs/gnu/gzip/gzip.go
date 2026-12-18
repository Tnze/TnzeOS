package gzip

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/build/source"
	"github.com/Tnze/TnzeOS/pkgs/gnu"
)

const Version = "1.15"

// https://ftp.gnu.org/gnu/gzip/gzip-1.15.tar.xz

// GzipPkg builds GNU gzip.
type GzipPkg struct {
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

	CC     build.Toolchain `dep-type:"build"`
	HostCC build.Toolchain `dep-type:"build"`
	Make   build.Pkg       `dep-type:"build" dep-name:"make"`

	LibC build.Pkg `dep-type:"runtime" dep-name:"glibc|musl"`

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

	if err := build.FillDeps(hostPkgs, targetPkgs, &pkg); err != nil {
		return nil, fmt.Errorf("failed to fill dependencies for gzip: %w", err)
	}
	return &pkg, nil
}

// Descriptor implements [build.Pkg].
func (p *GzipPkg) Descriptor() *build.PkgDesc {
	return build.Descriptor("gzip", p.Source.Descriptor().Version, build.CategoryDefault, p)
}

// Evaluate implements [build.Pkg].
func (p *GzipPkg) Evaluate(ctx build.BuildContext) error {
	src, err := ctx.Input(build.OutputPath(p.Source))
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
	if err := ctx.Run("cp", "-a", src, workSrc); err != nil {
		return err
	}
	gzipC := filepath.Join(workSrc, "gzip.c")
	if err := ctx.Run("sed", "-i", `/#include <signal\.h>/d`, gzipC); err != nil {
		return err
	}
	if err := ctx.Run("sed", "-i", `0,/#include "gzip\.h"/s//#include <signal.h>\n&/`, gzipC); err != nil {
		return err
	}

	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	ctx.SetEnv("MAKEFLAGS", "--jobserver-auth=fifo:"+ctx.JobServer())
	ctx.SetEnv("CFLAGS", strings.Join(slices.Concat(p.CC.CFLAGS, []string{"--sysroot=/sysroot"}), " "))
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
		// "--with-sysroot=/sysroot",
		p.PlatformTriplets.BuildArg(),
		p.PlatformTriplets.HostArg(),
		"CC=" + p.CC.CC,
		"CC_FOR_BUILD=" + p.HostCC.CC,
		"CFLAGS=-std=c99",
	}
	if err := ctx.Run(cmdline...); err != nil {
		return err
	}
	if err := ctx.Run("make"); err != nil {
		return err
	}
	return ctx.Run("make", "install", "DESTDIR="+ctx.Output())
}

var _ build.Pkg = (*GzipPkg)(nil)
