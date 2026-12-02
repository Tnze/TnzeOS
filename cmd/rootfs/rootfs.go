package main

import (
	"fmt"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/build/bundle"
	"github.com/Tnze/TnzeOS/bundles/base"
	"github.com/Tnze/TnzeOS/bundles/common"
	"github.com/Tnze/TnzeOS/bundles/rootfs"
	"github.com/Tnze/TnzeOS/pkgs/execline"
	"github.com/Tnze/TnzeOS/pkgs/gnu/bash"
	"github.com/Tnze/TnzeOS/pkgs/gnu/coreutils"
	utillinux "github.com/Tnze/TnzeOS/pkgs/gnu/util-linux"
	"github.com/Tnze/TnzeOS/pkgs/s6"
	s6linuxinit "github.com/Tnze/TnzeOS/pkgs/s6-linux-init"
	"github.com/Tnze/TnzeOS/pkgs/skalibs"
	"github.com/Tnze/TnzeOS/pkgs/source"
)

// Defaults for the aarch64 glibc + s6 rootfs.
const (
	defaultTriplet = "aarch64-linux-gnu"
	defaultArch    = "arm64"
	defaultBuild   = "x86_64-pc-linux-gnu"
)

// rootfsOptions selects the target and the init system of the rootfs.
type rootfsOptions struct {
	// Triplet is the GNU triplet of the target, e.g. "aarch64-linux-gnu".
	Triplet string
	// KernelArch is the kernel arch name used for headers, e.g. "arm64".
	KernelArch string
	// BuildTriplet is the GNU triplet of the build machine.
	BuildTriplet string
	// LibC selects the target C library.
	LibC base.Kind
	// Init selects the init system. Only "s6" is implemented.
	Init string
	// Base overrides the basic rootfs file tree. When nil, defaultBase is
	// used.
	Base *rootfs.Base
	// BaseFiles replaces the package that installs the basic file tree. When
	// set, Base is ignored.
	BaseFiles build.Pkg
}

func (o *rootfsOptions) setDefaults() {
	if o.Triplet == "" {
		o.Triplet = defaultTriplet
	}
	if o.KernelArch == "" {
		o.KernelArch = defaultArch
	}
	if o.BuildTriplet == "" {
		o.BuildTriplet = defaultBuild
	}
	if o.LibC == "" {
		o.LibC = base.GLibC
	}
	if o.Init == "" {
		o.Init = "s6"
	}
}

// newRootfs prepares the cross base, every target package, and the base file
// tree. It returns a bundle that merges them into one rootfs output. It does
// not build anything; the executor does that.
//
// The base file tree is installed by a replaceable package, so callers can
// override the environment through opts.Base or opts.BaseFiles.
func newRootfs(prebuilts *common.HostPrebuiltPkgs, opts rootfsOptions) (*bundle.Bundle, error) {
	opts.setDefaults()
	if opts.Init != "s6" {
		return nil, fmt.Errorf("rootfs: unsupported init %q (only \"s6\" is implemented)", opts.Init)
	}

	var libcSource *source.SourcePkg
	switch opts.LibC {
	case base.GLibC:
		libcSource = sourcePkg("glibc", "2.44", "dl/glibc-2.44.tar.xz")
	case base.Musl:
		libcSource = sourcePkg("musl", "1.2.6", "dl/musl-1.2.6.tar.gz")
	default:
		return nil, fmt.Errorf("rootfs: unsupported libc %q", opts.LibC)
	}

	// Sources for the cross toolchain. base.New warms them up with the
	// prebuilt host tools.
	toolchainSources := []*source.SourcePkg{
		sourcePkg("binutils", "2.47", "dl/binutils-2.47.tar.lz"),
		sourcePkg("gcc", "16.2.0", "dl/gcc-16.2.0.tar.xz"),
		libcSource,
		sourcePkg("linux", "7.3.1", "dl/linux-7.3.1.tar.xz"),
		sourcePkg("rsync", "3.5.2", "dl/rsync-3.5.2.tar.gz"),
	}
	for _, src := range toolchainSources {
		if err := build.Fill(src, prebuilts); err != nil {
			return nil, fmt.Errorf("fill source %s: %w", src.Name, err)
		}
	}

	env, err := base.New(prebuilts, base.Options{
		Kind:       opts.LibC,
		Target:     opts.Triplet,
		KernelArch: opts.KernelArch,
		Build:      opts.BuildTriplet,
		Sources: base.Sources{
			Binutils: toolchainSources[0],
			GCC:      toolchainSources[1],
			LibC:     toolchainSources[2],
			Linux:    toolchainSources[3],
			Rsync:    toolchainSources[4],
		},
	})
	if err != nil {
		return nil, fmt.Errorf("rootfs: prepare base: %w", err)
	}
	tc := env.Toolchain
	if tc == nil {
		return nil, fmt.Errorf("rootfs: base has no toolchain")
	}

	// appSource creates a source package that extracts with the prebuilt host
	// base.
	appSource := func(name, version, path string) (*source.SourcePkg, error) {
		src := sourcePkg(name, version, path)
		if err := build.Fill(src, prebuilts); err != nil {
			return nil, fmt.Errorf("fill source %s: %w", name, err)
		}
		return src, nil
	}

	skalibsSrc, err := appSource("skalibs", skalibs.Version, "dl/skalibs-2.16.0.0.tar.gz")
	if err != nil {
		return nil, err
	}
	execlineSrc, err := appSource("execline", execline.Version, "dl/execline-2.10.0.0.tar.gz")
	if err != nil {
		return nil, err
	}
	s6Src, err := appSource("s6", s6.Version, "dl/s6-2.15.1.1.tar.gz")
	if err != nil {
		return nil, err
	}
	s6InitSrc, err := appSource("s6-linux-init", s6linuxinit.Version, "dl/s6-linux-init-1.2.0.2.tar.gz")
	if err != nil {
		return nil, err
	}
	bashSrc, err := appSource("bash", bash.Version, "dl/bash-5.3.tar.gz")
	if err != nil {
		return nil, err
	}
	coreutilsSrc, err := appSource("coreutils", coreutils.Version, "dl/coreutils-9.12.tar.xz")
	if err != nil {
		return nil, err
	}
	utilLinuxSrc, err := appSource("util-linux", utillinux.Version, "dl/util-linux-2.42.4.tar.xz")
	if err != nil {
		return nil, err
	}

	// The skarnet.org packages need each other in the target sysroot, so they
	// are wired explicitly instead of relying on dep-name lookups.
	skalibsPkg := &skalibs.SkalibsPkg{
		Source:         skalibsSrc,
		Target:         opts.Triplet,
		CC:             tc.GCC,
		TargetBinUtils: tc.Binutils,
		LibC:           tc.LibC,
		KernelHeaders:  tc.Headers,
	}
	execlinePkg := &execline.ExeclinePkg{
		Source:         execlineSrc,
		Skalibs:        skalibsPkg,
		Target:         opts.Triplet,
		CC:             tc.GCC,
		TargetBinUtils: tc.Binutils,
		LibC:           tc.LibC,
		KernelHeaders:  tc.Headers,
	}
	s6Pkg := &s6.S6Pkg{
		Source:         s6Src,
		Skalibs:        skalibsPkg,
		Execline:       execlinePkg,
		Target:         opts.Triplet,
		CC:             tc.GCC,
		TargetBinUtils: tc.Binutils,
		LibC:           tc.LibC,
		KernelHeaders:  tc.Headers,
	}
	s6InitPkg := &s6linuxinit.S6LinuxInitPkg{
		Source:         s6InitSrc,
		Skalibs:        skalibsPkg,
		Execline:       execlinePkg,
		S6:             s6Pkg,
		Target:         opts.Triplet,
		CC:             tc.GCC,
		TargetBinUtils: tc.Binutils,
		LibC:           tc.LibC,
		KernelHeaders:  tc.Headers,
	}
	bashPkg := &bash.BashPkg{
		Source:         bashSrc,
		Target:         opts.Triplet,
		Build:          opts.BuildTriplet,
		CC:             tc.GCC,
		TargetBinUtils: tc.Binutils,
		BuildCC:        &prebuilts.GCC,
		LibC:           tc.LibC,
		KernelHeaders:  tc.Headers,
	}
	coreutilsPkg := &coreutils.CoreutilsPkg{
		Source:         coreutilsSrc,
		Target:         opts.Triplet,
		Build:          opts.BuildTriplet,
		CC:             tc.GCC,
		TargetBinUtils: tc.Binutils,
		BuildCC:        &prebuilts.GCC,
		LibC:           tc.LibC,
		KernelHeaders:  tc.Headers,
	}
	utilLinuxPkg := &utillinux.RootfsPkg{
		Source:         utilLinuxSrc,
		Target:         opts.Triplet,
		Build:          opts.BuildTriplet,
		CC:             tc.GCC,
		TargetBinUtils: tc.Binutils,
		BuildCC:        &prebuilts.GCC,
		LibC:           tc.LibC,
		KernelHeaders:  tc.Headers,
	}

	for _, pkg := range []build.Pkg{
		skalibsPkg, execlinePkg, s6Pkg, s6InitPkg,
		bashPkg, coreutilsPkg, utilLinuxPkg,
	} {
		if err := build.Fill(pkg, env); err != nil {
			return nil, fmt.Errorf("fill %s: %w", pkg.Descriptor().Name, err)
		}
	}

	basePkg := opts.BaseFiles
	if basePkg == nil {
		files := opts.Base
		if files == nil {
			files = defaultBase(opts.Triplet, string(opts.LibC))
		}
		basePkg = &rootfs.Pkg{Files: files}
	}
	if err := build.Fill(basePkg, env); err != nil {
		return nil, fmt.Errorf("fill base files: %w", err)
	}

	// The bundle merges each member's runtime closure. The base file tree is
	// last so its /etc configuration and entry points win over package files.
	return &bundle.Bundle{
		Name:    "rootfs",
		Version: "1.0.0",
		Packages: []build.Pkg{
			tc.LibC,
			bashPkg,
			coreutilsPkg,
			skalibsPkg,
			execlinePkg,
			s6Pkg,
			s6InitPkg,
			utilLinuxPkg,
			basePkg,
		},
		CoreUtils: &prebuilts.CoreUtils,
	}, nil
}

func sourcePkg(name, version, path string) *source.SourcePkg {
	return &source.SourcePkg{Name: name, Version: version, Path: path}
}
