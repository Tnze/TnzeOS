package rpi

import (
	"fmt"
	"iter"
	"runtime"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/build/source"
	"github.com/Tnze/TnzeOS/pkgs/build/gnu"
	"github.com/Tnze/TnzeOS/pkgs/build/gnu/binutils"
	"github.com/Tnze/TnzeOS/pkgs/build/gnu/gcc"
	"github.com/Tnze/TnzeOS/pkgs/build/llvm"
	"github.com/Tnze/TnzeOS/pkgs/bundles/base"
	"github.com/Tnze/TnzeOS/pkgs/bundles/bootstrap"
)

// HostPkgs is the Raspberry Pi host package set. It combines the prebuilt
// bootstrap bundle, the common source-built host tools and the variant's
// cross toolchain. Every package runs on the build machine.
type HostPkgs struct {
	prebuilts     *bootstrap.Bundle
	baseHostTools *base.HostToolsBundle

	Clang         *llvm.ClangPkg
	CrossBinUtils *binutils.BinutilsPkg
	CrossGCC      *gcc.GCCPkg
}

// NewHostPkgs resolves the Raspberry Pi host packages from source on top of
// the prebuilt bootstrap bundle for the given image variant.
func NewHostPkgs(prebuilts *bootstrap.Bundle, baseHostTools *base.HostToolsBundle, linuxHeaders build.Pkg, sourceManager *source.SourceManager, variant string) (*HostPkgs, error) {
	variant, err := normalizeVariant(variant)
	if err != nil {
		return nil, err
	}
	target, gccArgs := variantTarget(variant)

	host := gnu.TargetTriplet(runtime.GOARCH)
	crossTriplets := gnu.PlatformTriplets{Build: host, Host: host, Target: target}

	crossBinutilsPkg, err := binutils.FromSource(prebuilts, prebuilts, sourceManager, crossTriplets)
	if err != nil {
		return nil, fmt.Errorf("rpi: resolve cross binutils for %s: %w", target, err)
	}

	// gcc-initial and glibc-initial bootstrap the compiler; the final cross
	// GCC supplies the target compiler runtime (libgcc and libstdc++) needed
	// by clang to build glibc and userland.
	crossGCCPkg, err := gcc.CrossFromSource(
		build.MultiProvider{prebuilts, baseHostTools, build.SimpleProvider{crossBinutilsPkg}},
		linuxHeaders,
		sourceManager,
		target,
		gccArgs,
	)
	if err != nil {
		return nil, fmt.Errorf("rpi: resolve cross gcc for %s: %w", target, err)
	}

	var clangTargets []llvm.Target
	if host != target {
		clangTargets = append(clangTargets, llvm.Target{
			Triple: host,
			RuntimeDeps: []build.Pkg{
				prebuilts.LibC,
				prebuilts.LibGCC,
				prebuilts.LibStdCXX,
			},
		})
	}
	clangTargets = append(clangTargets, llvm.Target{
		Triple:      target,
		RuntimeDeps: []build.Pkg{crossGCCPkg.TargetLibGCC(), crossGCCPkg.TargetLibStdCXX()},
	})
	clangPkg, err := llvm.FromSource(
		build.MultiProvider{prebuilts, baseHostTools},
		build.MultiProvider{prebuilts, baseHostTools},
		sourceManager,
		host,
		variantLLVMTargets(variant, host),
		clangTargets,
	)
	if err != nil {
		return nil, fmt.Errorf("rpi: resolve clang for %s: %w", variant, err)
	}

	return &HostPkgs{
		prebuilts:     prebuilts,
		baseHostTools: baseHostTools,
		Clang:         clangPkg,
		CrossBinUtils: crossBinutilsPkg,
		CrossGCC:      crossGCCPkg,
	}, nil
}

// SetTargetLibC attaches the final target C library to the Clang toolchain so
// software built afterwards depends on it as a runtime library.
func (h *HostPkgs) SetTargetLibC(target string, libc build.Pkg) error {
	return h.Clang.SetTargetLibC(target, libc)
}

// AllPkgs implements [build.PkgProvider].
func (h *HostPkgs) AllPkgs() iter.Seq[build.Pkg] {
	return func(yield func(build.Pkg) bool) {
		if h.Clang != nil && !yield(h.Clang) {
			return
		}
		if h.CrossBinUtils != nil && !yield(h.CrossBinUtils) {
			return
		}
		if h.CrossGCC != nil && !yield(h.CrossGCC) {
			return
		}
		for pkg := range h.prebuilts.AllPkgs() {
			if !yield(pkg) {
				return
			}
		}
		for pkg := range h.baseHostTools.AllPkgs() {
			if !yield(pkg) {
				return
			}
		}
	}
}

var _ build.PkgProvider = (*HostPkgs)(nil)
