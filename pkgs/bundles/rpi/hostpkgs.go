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
	"github.com/Tnze/TnzeOS/pkgs/build/linux"
	"github.com/Tnze/TnzeOS/pkgs/build/llvm"
	"github.com/Tnze/TnzeOS/pkgs/build/rsync"
	"github.com/Tnze/TnzeOS/pkgs/bundles/base"
	"github.com/Tnze/TnzeOS/pkgs/bundles/bootstrap"
)

// HostPkgs is the Raspberry Pi host package set. It combines the prebuilt
// bootstrap bundle, the common source-built host tools and the variant's
// cross toolchain. Every package runs on the build machine.
type HostPkgs struct {
	*base.HostToolsBundle

	Clang         *llvm.ClangPkg
	CrossBinUtils *binutils.BinutilsPkg
	CrossGCC      *gcc.GCCPkg
	Rsync         build.Pkg

	// LinuxHeaders is the target kernel headers package used to build the
	// cross toolchain. TargetPkgs exposes the same package as its sysroot
	// linux-headers.
	LinuxHeaders build.Pkg
}

// NewHostPkgs resolves the Raspberry Pi host packages from source on top of
// the prebuilt bootstrap bundle for the given image variant.
func NewHostPkgs(prebuilts *bootstrap.Bundle, sourceManager *source.SourceManager, variant string) (*HostPkgs, error) {
	variant, err := normalizeVariant(variant)
	if err != nil {
		return nil, err
	}
	target, gccArgs := variantTarget(variant)

	host := gnu.TargetTriplet(runtime.GOARCH)
	hostTriplets := gnu.PlatformTriplets{Build: host, Host: host, Target: host}
	crossTriplets := gnu.PlatformTriplets{Build: host, Host: host, Target: target}
	targetTriplets := gnu.PlatformTriplets{Build: host, Host: target, Target: target}

	hostTools, err := base.FromSource(prebuilts, sourceManager)
	if err != nil {
		return nil, fmt.Errorf("rpi: resolve host tools: %w", err)
	}

	hostPkgs := &HostPkgs{HostToolsBundle: hostTools}
	hostPkgs.Rsync, err = rsync.FromSource(hostTools.HostPkgs(), hostTools.HostPkgs(), sourceManager, hostTriplets)
	if err != nil {
		return nil, fmt.Errorf("rpi: resolve rsync: %w", err)
	}

	// Building the cross toolchain itself must use the bootstrap host compiler
	// from prebuilts, not the variant Clang exposed first by HostPkgs.AllPkgs
	// for target packages.
	bootstrapHostPkgs := build.MultiProvider{
		hostTools.HostPkgs(),
		build.SimpleProvider{hostPkgs.Rsync},
	}

	headers, err := linux.FromSource(bootstrapHostPkgs, sourceManager)
	if err != nil {
		return nil, fmt.Errorf("rpi: resolve linux headers: %w", err)
	}
	headers.Arch = variantKernelArch(variant)
	hostPkgs.LinuxHeaders = headers

	crossBinutils, err := binutils.FromSource(bootstrapHostPkgs, bootstrapHostPkgs, sourceManager, crossTriplets)
	if err != nil {
		return nil, fmt.Errorf("rpi: resolve cross binutils for %s: %w", target, err)
	}
	hostPkgs.CrossBinUtils = crossBinutils

	// gcc-initial and glibc-initial bootstrap the compiler; the final cross
	// GCC supplies the target compiler runtime (libgcc and libstdc++) needed
	// by clang to build glibc and userland.
	crossGCC, err := gcc.CrossFromSource(
		bootstrapHostPkgs,
		bootstrapHostPkgs,
		crossBinutils,
		headers,
		sourceManager,
		crossTriplets,
		targetTriplets,
		gccArgs,
	)
	if err != nil {
		return nil, fmt.Errorf("rpi: resolve cross gcc for %s: %w", target, err)
	}
	hostPkgs.CrossGCC = crossGCC

	// Clang serves the variant target and, when cross-compiling, the build
	// machine so host tools may also be compiled with it. Runtime libraries are
	// declared per target here; the final target libc is attached later by
	// SetTargetLibC once glibc has been resolved.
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
		RuntimeDeps: []build.Pkg{crossGCC.TargetLibGCC(), crossGCC.TargetLibStdCXX()},
	})
	hostPkgs.Clang, err = llvm.FromSource(
		hostTools.HostPkgs(),
		hostTools.HostPkgs(),
		sourceManager,
		host,
		variantLLVMTargets(variant, host),
		clangTargets,
	)
	if err != nil {
		return nil, fmt.Errorf("rpi: resolve clang for %s: %w", variant, err)
	}

	return hostPkgs, nil
}

// SetTargetLibC attaches the final target C library to the Clang toolchain so
// software built afterwards depends on it as a runtime library.
func (h *HostPkgs) SetTargetLibC(target string, libc build.Pkg) error {
	return h.Clang.SetTargetLibC(target, libc)
}

// HostPkgs returns h as the complete host package provider.
func (h *HostPkgs) HostPkgs() build.PkgProvider { return h }

// AllPkgs implements [build.PkgProvider].
func (h *HostPkgs) AllPkgs() iter.Seq[build.Pkg] {
	return func(yield func(build.Pkg) bool) {
		// Expose the variant toolchain first so target packages select Clang
		// even when the target triplet equals the host triplet (native arm64
		// build on an aarch64 machine). The prebuilt bootstrap toolchain stays
		// available after it for host-side dependency resolution.
		for _, pkg := range [...]build.Pkg{
			h.Clang,
			h.Rsync,
			h.CrossBinUtils,
			h.CrossGCC,
		} {
			if pkg != nil && !yield(pkg) {
				return
			}
		}
		for pkg := range h.HostToolsBundle.HostPkgs().AllPkgs() {
			if !yield(pkg) {
				return
			}
		}
	}
}

var _ build.PkgProvider = (*HostPkgs)(nil)
