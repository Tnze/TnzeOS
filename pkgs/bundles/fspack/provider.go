// Package fspack defines the package set used by cmd/fspack to test filesystem
// image generation.
package fspack

import (
	"fmt"
	"iter"
	"runtime"
	"slices"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/build/source"
	"github.com/Tnze/TnzeOS/pkgs/build/gnu"
	"github.com/Tnze/TnzeOS/pkgs/build/gnu/autoconf"
	"github.com/Tnze/TnzeOS/pkgs/build/gnu/automake"
	"github.com/Tnze/TnzeOS/pkgs/build/gnu/libtool"
	btrfsutils "github.com/Tnze/TnzeOS/pkgs/build/linux/btrfs-utils"
	e2fsprogs "github.com/Tnze/TnzeOS/pkgs/build/linux/e2fsprogs"
	erofsutils "github.com/Tnze/TnzeOS/pkgs/build/linux/erofs-utils"
	f2fstools "github.com/Tnze/TnzeOS/pkgs/build/linux/f2fs-tools"
	utillinux "github.com/Tnze/TnzeOS/pkgs/build/linux/util-linux"
	"github.com/Tnze/TnzeOS/pkgs/build/perl"
	"github.com/Tnze/TnzeOS/pkgs/build/pkgconf"
	"github.com/Tnze/TnzeOS/pkgs/build/zlib"
	"github.com/Tnze/TnzeOS/pkgs/build/zstd"
	"github.com/Tnze/TnzeOS/pkgs/bundles/bootstrap"
	"github.com/Tnze/TnzeOS/pkgs/images"
)

// Provider is the set of packages built by fspack.
type Provider struct {
	Perl     build.Pkg
	Autoconf build.Pkg
	Automake build.Pkg
	Libtool  build.Pkg
	Pkgconf  build.Pkg

	ErofsUtils build.Pkg
	UtilLinux  build.Pkg
	E2FSProgs  build.Pkg
	F2FSTools  build.Pkg
	BtrfsUtils build.Pkg

	TestRootfs *TestRootfsPkg

	ErofsImage build.Pkg
	Ext4Image  build.Pkg
	F2FSImage  build.Pkg
	BtrfsImage build.Pkg
}

// FromSource resolves all packages using prebuilt packages for bootstrap tools
// and sourceManager for upstream sources.
func FromSource(prebuilts *bootstrap.Bundle, sourceManager *source.SourceManager, arch string) (*Provider, error) {
	host := gnu.TargetTriplet(runtime.GOARCH)
	targetTriplet := gnu.TargetTriplet(arch)
	triplets := gnu.PlatformTriplets{Build: host, Host: host, Target: targetTriplet}
	hostTriplets := gnu.PlatformTriplets{Build: host, Host: host, Target: host}

	var p Provider
	var err error

	if p.Perl, err = perl.FromSource(prebuilts, prebuilts, sourceManager, hostTriplets); err != nil {
		return nil, fmt.Errorf("failed to resolve perl: %w", err)
	}
	if p.Autoconf, err = autoconf.FromSource(
		build.MultiProvider{prebuilts, build.SimpleProvider{p.Perl}},
		prebuilts, sourceManager, hostTriplets,
	); err != nil {
		return nil, fmt.Errorf("failed to resolve autoconf: %w", err)
	}
	if p.Automake, err = automake.FromSource(
		build.MultiProvider{prebuilts, build.SimpleProvider{p.Perl, p.Autoconf}},
		prebuilts, sourceManager, hostTriplets,
	); err != nil {
		return nil, fmt.Errorf("failed to resolve automake: %w", err)
	}
	if p.Libtool, err = libtool.FromSource(prebuilts, prebuilts, sourceManager, hostTriplets); err != nil {
		return nil, fmt.Errorf("failed to resolve libtool: %w", err)
	}
	if p.Pkgconf, err = pkgconf.FromSource(prebuilts, prebuilts, sourceManager, hostTriplets); err != nil {
		return nil, fmt.Errorf("failed to resolve pkgconf: %w", err)
	}
	hostZlib, err := zlib.FromSource(prebuilts, prebuilts, sourceManager, hostTriplets)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve host zlib: %w", err)
	}
	hostZstd, err := zstd.FromSource(prebuilts, prebuilts, sourceManager, hostTriplets)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve host zstd: %w", err)
	}

	autotoolsPkgs := build.MultiProvider{
		prebuilts,
		build.SimpleProvider{p.Perl, p.Autoconf, p.Automake, p.Libtool, p.Pkgconf, hostZlib, hostZstd},
	}

	runtimePkgs := build.MultiProvider{prebuilts, build.SimpleProvider{hostZstd}}
	if p.ErofsUtils, err = erofsutils.FromSource(autotoolsPkgs, runtimePkgs, sourceManager, triplets); err != nil {
		return nil, fmt.Errorf("failed to resolve erofs-utils: %w", err)
	}
	if p.UtilLinux, err = utillinux.FromSource(autotoolsPkgs, prebuilts, sourceManager, triplets); err != nil {
		return nil, fmt.Errorf("failed to resolve util-linux: %w", err)
	}
	if p.E2FSProgs, err = e2fsprogs.FromSource(
		build.MultiProvider{build.SimpleProvider{p.UtilLinux}, autotoolsPkgs},
		prebuilts, sourceManager, triplets,
	); err != nil {
		return nil, fmt.Errorf("failed to resolve e2fsprogs: %w", err)
	}
	if p.F2FSTools, err = f2fstools.FromSource(autotoolsPkgs, prebuilts, sourceManager, triplets); err != nil {
		return nil, fmt.Errorf("failed to resolve f2fs-tools: %w", err)
	}
	if p.BtrfsUtils, err = btrfsutils.FromSource(
		build.MultiProvider{build.SimpleProvider{p.UtilLinux, p.E2FSProgs}, autotoolsPkgs},
		prebuilts, sourceManager, triplets,
	); err != nil {
		return nil, fmt.Errorf("failed to resolve btrfs-utils: %w", err)
	}

	hostPkgs := build.MultiProvider{
		autotoolsPkgs,
		build.SimpleProvider{p.E2FSProgs, p.F2FSTools, p.BtrfsUtils, p.ErofsUtils},
	}
	p.TestRootfs = &TestRootfsPkg{
		Shell:     prebuilts.Bash,
		CoreUtils: prebuilts.CoreUtils,
	}

	if p.ErofsImage, err = images.NewEroFSImage(hostPkgs, p.TestRootfs); err != nil {
		return nil, fmt.Errorf("failed to create erofs image package: %w", err)
	}
	if p.Ext4Image, err = images.NewExt4Image(hostPkgs, p.TestRootfs); err != nil {
		return nil, fmt.Errorf("failed to create ext4 image package: %w", err)
	}
	if p.F2FSImage, err = images.NewF2FSImage(hostPkgs, p.TestRootfs); err != nil {
		return nil, fmt.Errorf("failed to create f2fs image package: %w", err)
	}
	if p.BtrfsImage, err = images.NewBtrFSImage(hostPkgs, p.TestRootfs); err != nil {
		return nil, fmt.Errorf("failed to create btrfs image package: %w", err)
	}

	return &p, nil
}

// AllPkgs implements [build.PkgProvider].
func (p *Provider) AllPkgs() iter.Seq[build.Pkg] {
	return slices.Values([]build.Pkg{
		p.Perl,
		p.Autoconf,
		p.Automake,
		p.Libtool,
		p.Pkgconf,
		p.ErofsUtils,
		p.UtilLinux,
		p.E2FSProgs,
		p.F2FSTools,
		p.BtrfsUtils,
		p.TestRootfs,
		p.ErofsImage,
		p.Ext4Image,
		p.F2FSImage,
		p.BtrfsImage,
	})
}

var _ build.PkgProvider = (*Provider)(nil)

// Images returns the filesystem image packages to build.
func (p *Provider) Images() []build.Pkg {
	return []build.Pkg{p.ErofsImage, p.Ext4Image, p.F2FSImage, p.BtrfsImage}
}
