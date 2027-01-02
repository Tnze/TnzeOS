package rpi

import (
	"fmt"
	"iter"
	"runtime"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/build/source"
	"github.com/Tnze/TnzeOS/pkgs/build/gnu"
	"github.com/Tnze/TnzeOS/pkgs/build/llvm"
	"github.com/Tnze/TnzeOS/pkgs/build/rsync"
	"github.com/Tnze/TnzeOS/pkgs/bundles/base"
	"github.com/Tnze/TnzeOS/pkgs/bundles/bootstrap"
)

// HostPkgs is the Raspberry Pi Zero W host package set. It combines the
// prebuilt bootstrap bundle, the common source-built host tools and the
// board's Clang cross toolchain. Every package runs on the build machine.
type HostPkgs struct {
	*base.HostToolsBundle

	Clang build.Pkg
	Rsync build.Pkg
}

// NewHostPkgs resolves the Raspberry Pi Zero W host packages from source on
// top of the prebuilt bootstrap bundle.
func NewHostPkgs(prebuilts *bootstrap.Bundle, sourceManager *source.SourceManager) (*HostPkgs, error) {
	host := gnu.TargetTriplet(runtime.GOARCH)
	triplets := gnu.PlatformTriplets{Build: host, Host: host, Target: ZeroWTarget}

	hostTools, err := base.FromSource(prebuilts, sourceManager)
	if err != nil {
		return nil, fmt.Errorf("rpi: resolve host tools: %w", err)
	}

	hostPkgs := &HostPkgs{HostToolsBundle: hostTools}
	hostPkgs.Clang, err = llvm.FromSource(hostTools.HostPkgs(), hostTools.HostPkgs(), sourceManager, triplets)
	if err != nil {
		return nil, fmt.Errorf("rpi: resolve clang: %w", err)
	}
	hostTriplets := gnu.PlatformTriplets{Build: host, Host: host, Target: host}
	hostPkgs.Rsync, err = rsync.FromSource(hostTools.HostPkgs(), hostTools.HostPkgs(), sourceManager, hostTriplets)
	if err != nil {
		return nil, fmt.Errorf("rpi: resolve rsync: %w", err)
	}
	return hostPkgs, nil
}

// HostPkgs returns h as the complete host package provider.
func (h *HostPkgs) HostPkgs() build.PkgProvider { return h }

// AllPkgs implements [build.PkgProvider].
func (h *HostPkgs) AllPkgs() iter.Seq[build.Pkg] {
	return func(yield func(build.Pkg) bool) {
		for pkg := range h.HostToolsBundle.HostPkgs().AllPkgs() {
			if !yield(pkg) {
				return
			}
		}
		if h.Clang != nil && !yield(h.Clang) {
			return
		}
		if h.Rsync != nil {
			yield(h.Rsync)
		}
	}
}

var _ build.PkgProvider = (*HostPkgs)(nil)
