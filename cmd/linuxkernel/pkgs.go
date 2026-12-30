package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/build/source"
	"github.com/Tnze/TnzeOS/bundles/bootstrap"
	"github.com/Tnze/TnzeOS/pkgs/bc"
	"github.com/Tnze/TnzeOS/pkgs/cmake"
	"github.com/Tnze/TnzeOS/pkgs/elfutils"
	"github.com/Tnze/TnzeOS/pkgs/flex"
	"github.com/Tnze/TnzeOS/pkgs/gnu"
	"github.com/Tnze/TnzeOS/pkgs/gnu/ncurses"
	"github.com/Tnze/TnzeOS/pkgs/linux"
	"github.com/Tnze/TnzeOS/pkgs/llvm"
	"github.com/Tnze/TnzeOS/pkgs/ninja"
	"github.com/Tnze/TnzeOS/pkgs/perl"
	"github.com/Tnze/TnzeOS/pkgs/pkgconf"
	"github.com/Tnze/TnzeOS/pkgs/python"
	"github.com/Tnze/TnzeOS/pkgs/zlib"
	"github.com/Tnze/TnzeOS/pkgs/zstd"
)

type kernelOptions struct {
	Defconfig     string
	ConfigFile    string
	ConfigOptions []string
}

type hostBasePkg struct {
	name    string
	version string
	pkgs    []build.Pkg
}

func (p *hostBasePkg) Name() string                { return p.name }
func (p *hostBasePkg) Version() string             { return p.version }
func (p *hostBasePkg) Category() build.PkgCategory { return build.CategoryDefault }

func (p *hostBasePkg) Evaluate(ctx build.BuildContext) error {
	// hostBase is a meta package describing a host tool environment. Its
	// members are declared as runtime dependencies so that consumers using
	// InstallBuild(hostBase) receive the whole environment in their build
	// root; InstallBuild dependencies are not propagated through tools.
	for _, pkg := range p.pkgs {
		if pkg != nil {
			ctx.InstallSysroot(pkg)
		}
	}
	return nil
}

var _ build.Pkg = (*hostBasePkg)(nil)

type localDirPkg struct {
	Dir  string
	Base build.Pkg
}

func (p *localDirPkg) Name() string                { return filepath.Base(filepath.Clean(p.Dir)) }
func (p *localDirPkg) Version() string             { return "1" }
func (p *localDirPkg) Category() build.PkgCategory { return build.CategoryDefault }

func (p *localDirPkg) Evaluate(ctx build.BuildContext) error {
	ctx.InstallBuild(p.Base)
	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	src, err := ctx.InputFS(os.DirFS(p.Dir), "module-src")
	if err != nil {
		return err
	}
	return ctx.Run("copy-module-source", "cp", "-a", src+"/.", ctx.Output())
}

var _ build.Pkg = (*localDirPkg)(nil)

func newHostBase(name string, prebuilts *bootstrap.Bundle, extra ...build.Pkg) build.Pkg {
	pkgs := []build.Pkg{
		prebuilts.LinuxHeaders,
		prebuilts.LibC,
		prebuilts.Bash,
		prebuilts.CoreUtils,
		prebuilts.DiffUtils,
		prebuilts.FindUtils,
		prebuilts.UtilLinux,
		prebuilts.GAwk,
		prebuilts.Grep,
		prebuilts.Sed,
		prebuilts.Bison,
		prebuilts.Tar,
		prebuilts.GZip,
		prebuilts.XZ,
		prebuilts.Make,
		prebuilts.M4,
		prebuilts.BinUtils,
		prebuilts.GCC,
		prebuilts.BZip2,
	}
	pkgs = append(pkgs, extra...)
	return &hostBasePkg{name: name, version: "1", pkgs: pkgs}
}

func newKernelPkg(prebuilts *bootstrap.Bundle, sourceManager *source.SourceManager, arch string, opts kernelOptions) (*linux.KernelPkg, error) {
	host := gnu.TargetTriplet(runtime.GOARCH)
	targetTriplet := gnu.TargetTriplet(arch)
	triplets := gnu.PlatformTriplets{Build: host, Host: host, Target: targetTriplet}
	hostTriplets := gnu.PlatformTriplets{Build: host, Host: host, Target: host}

	hostPython, err := python.FromSource(prebuilts, prebuilts, sourceManager, hostTriplets)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve host python: %w", err)
	}
	hostZstd, err := zstd.FromSource(prebuilts, prebuilts, sourceManager, hostTriplets)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve host zstd: %w", err)
	}
	hostZlib, err := zlib.FromSource(prebuilts, prebuilts, sourceManager, hostTriplets)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve host zlib: %w", err)
	}
	hostNcurses, err := ncurses.FromSource(prebuilts, prebuilts, sourceManager, hostTriplets)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve host ncurses: %w", err)
	}

	// CMake and Ninja do not exist as prebuilts; build them from source for
	// the host before building Clang from source.
	cmakePkg, err := cmake.FromSource(prebuilts, prebuilts, sourceManager, triplets)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve cmake: %w", err)
	}
	ninjaPkg, err := ninja.FromSource(
		build.MultiProvider{build.SimpleProvider{cmakePkg}, prebuilts},
		prebuilts, sourceManager, triplets,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve ninja: %w", err)
	}
	clangPkg, err := llvm.FromSource(
		build.MultiProvider{build.SimpleProvider{cmakePkg, ninjaPkg, hostPython}, prebuilts},
		build.MultiProvider{build.SimpleProvider{hostZstd, hostNcurses}, prebuilts},
		sourceManager, triplets)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve clang: %w", err)
	}

	pkgconfPkg, err := pkgconf.FromSource(prebuilts, prebuilts, sourceManager, triplets)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve pkgconf: %w", err)
	}
	perlPkg, err := perl.FromSource(prebuilts, prebuilts, sourceManager, triplets)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve perl: %w", err)
	}

	hostBase := newHostBase("host-base", prebuilts, hostZlib, pkgconfPkg, perlPkg)

	flexSrc, err := sourceManager.Fetch("flex")
	if err != nil {
		return nil, fmt.Errorf("failed to fetch flex source: %w", err)
	}
	flexPkg := &flex.FlexPkg{Source: flexSrc, Base: hostBase}

	bcSrc, err := sourceManager.Fetch("bc")
	if err != nil {
		return nil, fmt.Errorf("failed to fetch bc source: %w", err)
	}
	bcPkg := &bc.BcPkg{Source: bcSrc, Base: hostBase}

	linuxSrc, err := sourceManager.Fetch("linux")
	if err != nil {
		return nil, fmt.Errorf("failed to fetch linux source: %w", err)
	}
	elfutilsSrc, err := sourceManager.Fetch("elfutils")
	if err != nil {
		return nil, fmt.Errorf("failed to fetch elfutils source: %w", err)
	}
	elfutilsPkg := &elfutils.ElfutilsPkg{Source: elfutilsSrc, Base: hostBase}
	kernelBase := newHostBase("kernel-base", prebuilts, hostZlib, clangPkg, elfutilsPkg)

	return &linux.KernelPkg{
		Source:        linuxSrc,
		Base:          kernelBase,
		Flex:          flexPkg,
		BC:            bcPkg,
		Arch:          linux.ArchName(arch),
		Defconfig:     opts.Defconfig,
		ConfigFile:    opts.ConfigFile,
		ConfigOptions: opts.ConfigOptions,
		LLVM:          true,
	}, nil
}
