// Package base provides the common host-side package set shared by board and
// system bundles.
package base

import (
	"fmt"
	"iter"
	"runtime"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/build/source"
	"github.com/Tnze/TnzeOS/pkgs/build/bc"
	"github.com/Tnze/TnzeOS/pkgs/build/cmake"
	"github.com/Tnze/TnzeOS/pkgs/build/dosfstools"
	"github.com/Tnze/TnzeOS/pkgs/build/elfutils"
	"github.com/Tnze/TnzeOS/pkgs/build/flex"
	"github.com/Tnze/TnzeOS/pkgs/build/gnu"
	"github.com/Tnze/TnzeOS/pkgs/build/gnu/autoconf"
	"github.com/Tnze/TnzeOS/pkgs/build/gnu/automake"
	"github.com/Tnze/TnzeOS/pkgs/build/gnu/cpio"
	"github.com/Tnze/TnzeOS/pkgs/build/gnu/libtool"
	"github.com/Tnze/TnzeOS/pkgs/build/gnu/mtools"
	"github.com/Tnze/TnzeOS/pkgs/build/gnu/ncurses"
	erofsutils "github.com/Tnze/TnzeOS/pkgs/build/linux/erofs-utils"
	"github.com/Tnze/TnzeOS/pkgs/build/ninja"
	"github.com/Tnze/TnzeOS/pkgs/build/openssl"
	"github.com/Tnze/TnzeOS/pkgs/build/perl"
	"github.com/Tnze/TnzeOS/pkgs/build/pkgconf"
	"github.com/Tnze/TnzeOS/pkgs/build/python"
	"github.com/Tnze/TnzeOS/pkgs/build/zlib"
	"github.com/Tnze/TnzeOS/pkgs/build/zstd"
	"github.com/Tnze/TnzeOS/pkgs/bundles/bootstrap"
)

// HostToolsBundle is the common set of host tools built from source on top of
// the prebuilt bootstrap bundle. Every package runs on the build machine and
// no target-specific cross toolchain is included.
//
// Use [FromSource] to construct it and [HostToolsBundle.HostPkgs] to combine
// it with the bootstrap bundle into a provider suitable as a project's
// HostPkgs base.
type HostToolsBundle struct {
	prebuilts *bootstrap.Bundle

	// Base is a meta package that installs the prebuilt bootstrap build
	// environment together with the common source-built host tools. Recipes
	// that accept a single Base package use it.
	Base build.Pkg

	CMake    build.Pkg
	Ninja    build.Pkg
	Pkgconf  build.Pkg
	Perl     build.Pkg
	Python   build.Pkg
	Autoconf build.Pkg
	Automake build.Pkg
	Libtool  build.Pkg
	OpenSSL  build.Pkg
	Flex     build.Pkg
	BC       build.Pkg
	Elfutils build.Pkg
	Zstd     build.Pkg
	ZLib     build.Pkg
	NCurses  build.Pkg

	Cpio       build.Pkg
	DosFSTools build.Pkg
	MTools     build.Pkg
	ErofsUtils build.Pkg
}

// FromSource resolves all host tools from source using the prebuilt bootstrap
// bundle for the build machine. It never builds for a target architecture.
func FromSource(prebuilts *bootstrap.Bundle, sourceManager *source.SourceManager) (*HostToolsBundle, error) {
	host := gnu.TargetTriplet(runtime.GOARCH)
	triplets := gnu.PlatformTriplets{Build: host, Host: host, Target: host}

	b := &HostToolsBundle{prebuilts: prebuilts}
	var err error

	if b.ZLib, err = zlib.FromSource(prebuilts, prebuilts, sourceManager, triplets); err != nil {
		return nil, fmt.Errorf("base: resolve zlib: %w", err)
	}
	if b.Zstd, err = zstd.FromSource(prebuilts, prebuilts, sourceManager, triplets); err != nil {
		return nil, fmt.Errorf("base: resolve zstd: %w", err)
	}
	if b.NCurses, err = ncurses.FromSource(prebuilts, prebuilts, sourceManager, triplets); err != nil {
		return nil, fmt.Errorf("base: resolve ncurses: %w", err)
	}

	if b.CMake, err = cmake.FromSource(prebuilts, prebuilts, sourceManager, triplets); err != nil {
		return nil, fmt.Errorf("base: resolve cmake: %w", err)
	}
	if b.Ninja, err = ninja.FromSource(
		build.MultiProvider{build.SimpleProvider{b.CMake}, prebuilts},
		prebuilts, sourceManager, triplets,
	); err != nil {
		return nil, fmt.Errorf("base: resolve ninja: %w", err)
	}
	if b.Pkgconf, err = pkgconf.FromSource(prebuilts, prebuilts, sourceManager, triplets); err != nil {
		return nil, fmt.Errorf("base: resolve pkgconf: %w", err)
	}
	if b.Perl, err = perl.FromSource(prebuilts, prebuilts, sourceManager, triplets); err != nil {
		return nil, fmt.Errorf("base: resolve perl: %w", err)
	}

	pythonHost := build.MultiProvider{
		build.SimpleProvider{b.ZLib, b.Zstd, b.NCurses},
		prebuilts,
	}
	if b.Python, err = python.FromSource(pythonHost, pythonHost, sourceManager, triplets); err != nil {
		return nil, fmt.Errorf("base: resolve python: %w", err)
	}

	if b.Autoconf, err = autoconf.FromSource(
		build.MultiProvider{build.SimpleProvider{b.Perl}, prebuilts},
		prebuilts, sourceManager, triplets,
	); err != nil {
		return nil, fmt.Errorf("base: resolve autoconf: %w", err)
	}
	if b.Automake, err = automake.FromSource(
		build.MultiProvider{build.SimpleProvider{b.Perl, b.Autoconf}, prebuilts},
		prebuilts, sourceManager, triplets,
	); err != nil {
		return nil, fmt.Errorf("base: resolve automake: %w", err)
	}
	if b.Libtool, err = libtool.FromSource(prebuilts, prebuilts, sourceManager, triplets); err != nil {
		return nil, fmt.Errorf("base: resolve libtool: %w", err)
	}
	if b.OpenSSL, err = openssl.FromSource(
		build.MultiProvider{build.SimpleProvider{b.Perl}, prebuilts},
		prebuilts, sourceManager, runtime.GOARCH,
	); err != nil {
		return nil, fmt.Errorf("base: resolve openssl: %w", err)
	}

	b.Base = b.NewHostBase("host-base")

	flexSrc, err := sourceManager.Fetch("flex")
	if err != nil {
		return nil, fmt.Errorf("base: fetch flex source: %w", err)
	}
	b.Flex = &flex.FlexPkg{Source: flexSrc, Base: b.Base}

	bcSrc, err := sourceManager.Fetch("bc")
	if err != nil {
		return nil, fmt.Errorf("base: fetch bc source: %w", err)
	}
	bcSrc.SetLicenseHint("GPL-3.0-or-later", "bc sources are GPLv3+; COPYING.LIB is the supplemental LGPLv3 text shipped alongside")
	b.BC = &bc.BcPkg{Source: bcSrc, Base: b.Base}

	elfutilsSrc, err := sourceManager.Fetch("elfutils")
	if err != nil {
		return nil, fmt.Errorf("base: fetch elfutils source: %w", err)
	}
	elfutilsSrc.SetLicenseHint("GPL-3.0-or-later OR LGPL-3.0-or-later", "elfutils source headers dual-license under GPLv3+ or LGPLv3+")
	b.Elfutils = &elfutils.ElfutilsPkg{Source: elfutilsSrc, Base: b.Base}

	cpioSrc, err := sourceManager.Fetch("cpio")
	if err != nil {
		return nil, fmt.Errorf("base: fetch cpio source: %w", err)
	}
	b.Cpio = &cpio.CpioPkg{Source: cpioSrc, Base: b.Base}

	dosfstoolsSrc, err := sourceManager.Fetch("dosfstools")
	if err != nil {
		return nil, fmt.Errorf("base: fetch dosfstools source: %w", err)
	}
	b.DosFSTools = &dosfstools.DosFSToolsPkg{Source: dosfstoolsSrc, Base: b.Base}

	mtoolsSrc, err := sourceManager.Fetch("mtools")
	if err != nil {
		return nil, fmt.Errorf("base: fetch mtools source: %w", err)
	}
	b.MTools = &mtools.MToolsPkg{Source: mtoolsSrc, Base: b.Base}

	if b.ErofsUtils, err = erofsutils.FromSource(
		b.HostPkgs(), b.HostPkgs(), sourceManager, triplets,
	); err != nil {
		return nil, fmt.Errorf("base: resolve erofs-utils: %w", err)
	}

	return b, nil
}

// HostPkgs returns a provider combining the prebuilt bootstrap bundle with the
// source-built host tools in this bundle. Use it as a project's base HostPkgs
// provider and add target-specific toolchains on top.
func (b *HostToolsBundle) HostPkgs() build.PkgProvider {
	return build.MultiProvider{b.prebuilts, b}
}

// NewHostBase returns a meta package describing a host build environment: the
// prebuilt bootstrap toolchain packages, the common source-built host tools,
// and extra packages. It is intended for recipes that only accept a single
// Base package.
func (b *HostToolsBundle) NewHostBase(name string, extra ...build.Pkg) build.Pkg {
	pkgs := []build.Pkg{
		b.prebuilts.LinuxHeaders,
		b.prebuilts.LibC,
		b.prebuilts.Bash,
		b.prebuilts.CoreUtils,
		b.prebuilts.DiffUtils,
		b.prebuilts.FindUtils,
		b.prebuilts.UtilLinux,
		b.prebuilts.GAwk,
		b.prebuilts.Grep,
		b.prebuilts.Sed,
		b.prebuilts.Bison,
		b.prebuilts.Tar,
		b.prebuilts.GZip,
		b.prebuilts.XZ,
		b.prebuilts.Make,
		b.prebuilts.M4,
		b.prebuilts.BinUtils,
		b.prebuilts.GCC,
		b.prebuilts.BZip2,
		b.Pkgconf,
		b.Perl,
		b.ZLib,
	}
	pkgs = append(pkgs, extra...)
	return &hostBasePkg{name: name, version: "1", pkgs: pkgs}
}

// AllPkgs implements [build.PkgProvider].
func (b *HostToolsBundle) AllPkgs() iter.Seq[build.Pkg] {
	return func(yield func(build.Pkg) bool) {
		for _, pkg := range [...]build.Pkg{
			b.Base,
			b.CMake,
			b.Ninja,
			b.Pkgconf,
			b.Perl,
			b.Python,
			b.Autoconf,
			b.Automake,
			b.Libtool,
			b.OpenSSL,
			b.Flex,
			b.BC,
			b.Elfutils,
			b.Zstd,
			b.ZLib,
			b.NCurses,
			b.Cpio,
			b.DosFSTools,
			b.MTools,
			b.ErofsUtils,
		} {
			if pkg != nil && !yield(pkg) {
				return
			}
		}
	}
}

var _ build.PkgProvider = (*HostToolsBundle)(nil)

type hostBasePkg struct {
	name    string
	version string
	pkgs    []build.Pkg
}

func (p *hostBasePkg) Name() string                { return p.name }
func (p *hostBasePkg) Version() string             { return p.version }
func (p *hostBasePkg) Category() build.PkgCategory { return build.CategoryDefault }

// Payloads implements [build.PayloadPkg]. hostBase produces no output of its
// own; its members enter the sysroot through InstallSysroot.
func (p *hostBasePkg) Payloads() []build.Pkg { return nil }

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
