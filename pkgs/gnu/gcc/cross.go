package gcc

import (
	"errors"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/pkgs/gnu/binutils"
	"github.com/Tnze/TnzeOS/pkgs/gnu/glibc"
	"github.com/Tnze/TnzeOS/pkgs/linux"
	"github.com/Tnze/TnzeOS/pkgs/musl"
	"github.com/Tnze/TnzeOS/pkgs/rsync"
	"github.com/Tnze/TnzeOS/pkgs/source"
)

// CrossToolchainOptions describes a cross toolchain to build.
type CrossToolchainOptions struct {
	// Target is the GNU triplet of the produced toolchain, e.g.
	// "aarch64-linux-gnu".
	Target string
	// KernelArch is the kernel arch name used to install headers, e.g. "arm64".
	KernelArch string
	// Build is the GNU triplet of the build machine.
	Build string
	// Languages is the front-end list of the final cross compiler, e.g.
	// "c,c++". Empty means "c". A Canadian cross bootstrap needs c++ so the
	// produced native compiler can build its own C++ front end.
	Languages string

	// Providers resolve host tools (bash, sed, binutils, gcc, ...) through
	// [build.Fill]. The caller supplies its prebuilt host packages here.
	Providers []any

	// Sources are the source packages for each component. Exactly one of GLibC
	// and Musl must be set; it selects the target C library.
	Binutils *source.SourcePkg
	GCC      *source.SourcePkg
	GLibC    *source.SourcePkg
	Musl     *source.SourcePkg
	Linux    *source.SourcePkg
	Rsync    *source.SourcePkg
}

// CrossToolchain holds the packages produced while building a cross
// toolchain. They are exposed so that callers can use the intermediate
// results, for example the target libc or the kernel headers, as
// dependencies of target packages.
type CrossToolchain struct {
	// Binutils is the cross binutils (assembler, linker, ...).
	Binutils build.Pkg
	// Headers installs the target kernel headers.
	Headers build.Pkg
	// GCCInitial is the bootstrap compiler without a target libc.
	GCCInitial build.Pkg
	// LibC is the target C library.
	LibC build.Pkg
	// GCC is the final cross compiler built against LibC.
	GCC build.Pkg
}

// NewCrossToolchain builds a complete cross toolchain:
//
//	binutils (cross) -> linux headers -> gcc-initial -> glibc (cross) -> gcc
//
// gcc-initial is a temporary cross compiler without a libc, used to build the
// target glibc. The final gcc is then built against that glibc.
func NewCrossToolchain(opts CrossToolchainOptions) (*CrossToolchain, error) {
	providers := opts.Providers

	// Resolve the extractor tools (tar/gzip/xz/lzip) for the source packages.
	for _, src := range []*source.SourcePkg{opts.Binutils, opts.GCC, opts.GLibC, opts.Musl, opts.Linux, opts.Rsync} {
		if src == nil {
			continue
		}
		if err := build.Fill(src, providers...); err != nil {
			return nil, err
		}
	}

	crossBinutils := &binutils.BinutilsPkg{
		Source: opts.Binutils,
		Target: opts.Target,
	}
	if err := build.Fill(crossBinutils, providers...); err != nil {
		return nil, err
	}

	headers := &linux.HeaderPkg{
		Source: opts.Linux,
		Arch:   opts.KernelArch,
	}
	rsyncPkg := &rsync.RsyncPkg{
		Source: opts.Rsync,
	}
	if err := build.Fill(rsyncPkg, providers...); err != nil {
		return nil, err
	}
	headers.Rsync = rsyncPkg
	if err := build.Fill(headers, providers...); err != nil {
		return nil, err
	}

	initial := &GCCInitialPkg{
		Source:         opts.GCC,
		Target:         opts.Target,
		TargetBinUtils: crossBinutils,
		LinuxHeaders:   headers,
	}
	if err := build.Fill(initial, providers...); err != nil {
		return nil, err
	}

	var libc build.Pkg
	switch {
	case opts.GLibC != nil:
		crossGLibC := &glibc.GLibCPkg{
			Source:         opts.GLibC,
			Target:         opts.Target,
			Build:          opts.Build,
			CC:             initial,
			TargetBinUtils: crossBinutils,
			KernelHeaders:  headers,
		}
		if err := build.Fill(crossGLibC, providers...); err != nil {
			return nil, err
		}
		libc = crossGLibC
	case opts.Musl != nil:
		crossMusl := &musl.MuslPkg{
			Source:         opts.Musl,
			Target:         opts.Target,
			CC:             initial,
			TargetBinUtils: crossBinutils,
		}
		if err := build.Fill(crossMusl, providers...); err != nil {
			return nil, err
		}
		libc = crossMusl
	default:
		return nil, errors.New("cross toolchain needs a GLibC or Musl source")
	}

	crossGCC := &GCCTargetPkg{
		Source:         opts.GCC,
		Target:         opts.Target,
		Languages:      opts.Languages,
		TargetBinUtils: crossBinutils,
		LibC:           libc,
		LinuxHeaders:   headers,
	}
	if err := build.Fill(crossGCC, providers...); err != nil {
		return nil, err
	}

	return &CrossToolchain{
		Binutils:   crossBinutils,
		Headers:    headers,
		GCCInitial: initial,
		LibC:       libc,
		GCC:        crossGCC,
	}, nil
}
