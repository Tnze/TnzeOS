package glibc

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/build/source"
	"github.com/Tnze/TnzeOS/pkgs/build/gnu"
)

type GLibCPkg struct {
	PkgName string
	Source  build.Pkg

	// Bash provides /bin/sh for the configure script and its helpers.
	Bash build.Pkg
	GAwk build.Pkg
	Grep build.Pkg
	Sed  build.Pkg

	CoreUtils build.Pkg
	DiffUtils build.Pkg
	FindUtils build.Pkg
	Make      build.Pkg
	Bison     build.Pkg
	M4        build.Pkg
	// GZip compresses the locale charmaps during install.
	GZip build.Pkg

	// Python is used by glibc's build scripts.
	Python build.Pkg

	// CC is the (cross) toolchain that produces the target libc.
	CC build.Toolchain
	// TargetBinUtils provides the target assembler/linker.
	BinUtils build.Pkg
	// KernelHeaders provides the target kernel headers, mounted in sysroot.
	KernelHeaders build.Pkg

	PlatformTriplets   gnu.PlatformTriplets
	ExtraConfigureArgs []string
}

func FromSource(hostPkgs, targetPkgs build.PkgProvider, sourceManager *source.SourceManager, triplets gnu.PlatformTriplets) (*GLibCPkg, error) {
	source, err := sourceManager.Fetch("glibc")
	if err != nil {
		return nil, err
	}
	source.SetLicenseHint("LGPL-2.1-or-later", "glibc is primarily LGPL-2.1-or-later; the root ships several historical GPL/LGPL license files")

	var pkg GLibCPkg
	pkg.Source = source
	pkg.PkgName = "glibc"
	pkg.PlatformTriplets = triplets

	if err := errors.Join(
		build.SelectToolchain(&pkg.CC, hostPkgs, triplets.Host),
		build.Assign(&pkg.Bash, hostPkgs, "bash"),
		build.Assign(&pkg.GAwk, hostPkgs, "gawk"),
		build.Assign(&pkg.Grep, hostPkgs, "grep"),
		build.Assign(&pkg.Sed, hostPkgs, "sed"),
		build.Assign(&pkg.CoreUtils, hostPkgs, "coreutils"),
		build.Assign(&pkg.DiffUtils, hostPkgs, "diffutils"),
		build.Assign(&pkg.FindUtils, hostPkgs, "findutils"),
		build.Assign(&pkg.Make, hostPkgs, "make"),
		build.Assign(&pkg.Bison, hostPkgs, "bison"),
		build.Assign(&pkg.M4, hostPkgs, "m4"),
		build.Assign(&pkg.GZip, hostPkgs, "gzip"),
		build.Assign(&pkg.Python, hostPkgs, "python"),
		build.Assign(&pkg.BinUtils, hostPkgs, "binutils"),
		build.Assign(&pkg.KernelHeaders, targetPkgs, "linux-headers"),
	); err != nil {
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
	for _, dep := range g.CC.RuntimeDeps {
		ctx.InstallSysroot(dep)
	}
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
	// glibc invokes $(CC) directly for preprocessing and assembly steps that
	// do not carry CFLAGS, so the toolchain's compiling flags must be part of
	// the CC command. A toolchain that selects its target through driver
	// flags (instead of a configured sysroot) also needs the sysroot there for
	// direct probes such as --print-file-name=crtbeginS.o. Linker flags stay
	// in LDFLAGS: glibc also runs compile-only probes with -Werror, which
	// reject unused linker options such as -fuse-ld=lld.
	ccFlags := slices.Concat([]string{g.CC.CC}, g.CC.CFLAGS)
	if len(g.CC.CFLAGS) > 0 {
		ccFlags = append(ccFlags, "--sysroot=/sysroot")
	}
	cc := strings.Join(ccFlags, " ")

	args = append(args, g.ExtraConfigureArgs...)
	args = append(args, "CC="+cc)
	args = append(args, "CPP="+g.CC.CPP)

	// The preprocessor is invoked separately by autoconf probes, so it needs
	// the targeting flags as well as the compiler.
	ctx.SetEnv("CPPFLAGS", strings.Join(slices.Concat([]string{"--sysroot=/sysroot"}, g.CC.CFLAGS), " "))
	if len(g.CC.CFLAGS) > 0 {
		// glibc takes CFLAGS from the environment in place of its own
		// default (-g -O2), so keep the default optimization flags.
		cflags := slices.Concat([]string{"-g", "-O2"}, g.CC.CFLAGS)
		ctx.SetEnv("CFLAGS", strings.Join(cflags, " "))
	}
	if s := strings.Join(g.CC.CFLAGS, " "); s != "" {
		// glibc's ASFLAGS only keeps -g* and -m* from CFLAGS, dropping
		// targeting flags such as --target=.
		ctx.SetEnv("ASFLAGS", s)
	}
	if s := strings.Join(g.CC.CXXFLAGS, " "); s != "" {
		ctx.SetEnv("CXXFLAGS", s)
	}
	if len(g.CC.LDFLAGS) > 0 {
		ldflags := slices.Concat(g.CC.LDFLAGS, []string{"--sysroot=/sysroot"})
		ctx.SetEnv("LDFLAGS", strings.Join(ldflags, " "))
	}

	if err := ctx.Run("configure", args...); err != nil {
		return err
	}

	libDir := "/usr/lib"
	configparms := fmt.Sprintf("slibdir=%s\nrtlddir=%s\nrootsbindir=/usr/bin\n", libDir, libDir)
	if _, err := ctx.InputString(configparms, "configparms"); err != nil {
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
