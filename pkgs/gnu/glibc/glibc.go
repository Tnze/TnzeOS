package glibc

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/build/source"
	"github.com/Tnze/TnzeOS/pkgs/gnu"
)

type GLibCPkg struct {
	PkgName string
	Source  build.Pkg `dep-type:"input"`

	// Bash provides /bin/sh for the configure script and its helpers.
	Bash build.Pkg `dep-type:"build" dep-name:"bash"`
	GAwk build.Pkg `dep-type:"build" dep-name:"gawk"`
	Grep build.Pkg `dep-type:"build" dep-name:"grep"`
	Sed  build.Pkg `dep-type:"build" dep-name:"sed"`

	CoreUtils build.Pkg `dep-type:"build" dep-name:"coreutils"`
	DiffUtils build.Pkg `dep-type:"build" dep-name:"diffutils"`
	FindUtils build.Pkg `dep-type:"build" dep-name:"findutils"`
	Make      build.Pkg `dep-type:"build" dep-name:"make"`
	Bison     build.Pkg `dep-type:"build" dep-name:"bison"`
	M4        build.Pkg `dep-type:"build" dep-name:"m4"`
	// GZip compresses the locale charmaps during install.
	GZip build.Pkg `dep-type:"build" dep-name:"gzip"`

	// Python is used by glibc's build scripts.
	Python build.Pkg `dep-type:"build" dep-name:"python"`

	// CC is the (cross) toolchain that produces the target libc.
	CC build.Toolchain `dep-type:"build"`
	// TargetBinUtils provides the target assembler/linker.
	BinUtils build.Pkg `dep-type:"build" dep-name:"binutils"`
	// KernelHeaders provides the target kernel headers, mounted in sysroot.
	KernelHeaders build.Pkg `dep-type:"sysroot" dep-name:"linux-headers"`

	PlatformTriplets   gnu.PlatformTriplets
	ExtraConfigureArgs []string
}

func FromSource(hostPkgs, targetPkgs build.PkgProvider, sourceManager *source.SourceManager, triplets gnu.PlatformTriplets) (*GLibCPkg, error) {
	source, err := sourceManager.Fetch("glibc")
	if err != nil {
		return nil, err
	}

	var pkg GLibCPkg
	pkg.Source = source
	pkg.PkgName = "glibc"
	pkg.PlatformTriplets = triplets

	if pkg.CC, err = build.SelectToolchain(hostPkgs, triplets.Host); err != nil {
		return nil, fmt.Errorf("failed to select C toolchain for glibc: %w", err)
	}

	if err := build.FillDeps(hostPkgs, targetPkgs, &pkg); err != nil {
		return nil, err
	}
	return &pkg, nil
}

// Name implements [build.Pkg].
func (g *GLibCPkg) Name() string {
	if g.PkgName == "" {
		return "glibc"
	}
	return g.PkgName
}

// Version implements [build.Pkg].
func (g *GLibCPkg) Version() string { return g.Source.Version() }

// Category implements [build.Pkg].
func (g *GLibCPkg) Category() build.PkgCategory { return build.CategoryDefault }

// Evaluate implements [build.Pkg].
func (g *GLibCPkg) Evaluate(ctx build.BuildContext) error {
	ctx.InstallBuild(g.Bash)
	ctx.InstallBuild(g.GAwk)
	ctx.InstallBuild(g.Grep)
	ctx.InstallBuild(g.Sed)
	ctx.InstallBuild(g.CoreUtils)
	ctx.InstallBuild(g.DiffUtils)
	ctx.InstallBuild(g.FindUtils)
	ctx.InstallBuild(g.Make)
	ctx.InstallBuild(g.Bison)
	ctx.InstallBuild(g.M4)
	ctx.InstallBuild(g.GZip)
	ctx.InstallBuild(g.Python)
	ctx.InstallBuild(g.CC)
	ctx.InstallBuild(g.BinUtils)
	ctx.InstallSysroot(g.KernelHeaders)

	src, err := ctx.InputPkg(g.Source, "source")
	if err != nil {
		return err
	}
	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	ctx.SetEnv("MAKEFLAGS", "--jobserver-auth=fifo:"+ctx.JobServer())

	args := []string{
		filepath.Join(src, "configure"),
		"--prefix=/usr",
		"--with-headers=/sysroot/usr/include",
		g.PlatformTriplets.BuildArg(),
		g.PlatformTriplets.HostArg(),
		g.PlatformTriplets.TargetArg(),
	}
	args = append(args, g.ExtraConfigureArgs...)
	args = append(args, "CC="+g.CC.CC)
	if s := strings.Join(g.CC.CFLAGS, " "); s != "" {
		ctx.SetEnv("CFLAGS", s)
	}
	if s := strings.Join(g.CC.CXXFLAGS, " "); s != "" {
		ctx.SetEnv("CXXFLAGS", s)
	}
	if s := strings.Join(g.CC.LDFLAGS, " "); s != "" {
		ctx.SetEnv("LDFLAGS", s)
	}

	if err := ctx.Run("configure", args...); err != nil {
		return err
	}

	libDir := "/usr/lib"
	configparms := fmt.Sprintf(
		`printf 'slibdir=%s\nrtlddir=%s\nrootsbindir=/usr/bin\n' > configparms`,
		libDir, libDir,
	)
	if err := ctx.Run("glibc-configparms", "bash", "-c", configparms); err != nil {
		return err
	}

	if err := ctx.Run("make", "make"); err != nil {
		return err
	}

	if err := ctx.Run("make-install", "make", "install", "DESTDIR="+ctx.Output()); err != nil {
		return err
	}

	// Provide the top-level layout symlinks expected by the system.
	out := ctx.Output()
	links := [][2]string{
		{"bin", "./usr/bin"},
		{"sbin", "./usr/sbin"},
		{"lib", "./usr/lib"},
	}
	if g.PlatformTriplets.Host == "x86_64-pc-linux-gnu" {
		links = append(links, [2]string{"lib64", "./usr/lib"})
	}
	if err := ctx.Run("mkdir", "mkdir", "-p", filepath.Join(out, "usr", "lib")); err != nil {
		return err
	}
	for _, link := range links {
		if err := ctx.Run("symlink", "ln", "-sfn", link[1], filepath.Join(out, link[0])); err != nil {
			return err
		}
	}
	return nil
}

var _ build.Pkg = (*GLibCPkg)(nil)
