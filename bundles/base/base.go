// Package base defines a target build environment built on top of the
// bootstrap prebuilts.
//
// A Base is a pair of bundles: a host bundle mounted at / that contains the
// build tools and the target compiler, and a sysroot bundle mounted at
// /sysroot that contains the target libc and kernel headers. Packages depend
// on both and take the compiler and libc from them, so they never branch on
// glibc versus musl.
package base

import (
	"fmt"
	"reflect"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/build/bundle"
	"github.com/Tnze/TnzeOS/bundles/common"
	"github.com/Tnze/TnzeOS/pkgs/gnu/gcc"
	"github.com/Tnze/TnzeOS/pkgs/source"
)

// Kind selects the target C library.
type Kind string

const (
	GLibC Kind = "glibc"
	Musl  Kind = "musl"
)

// Sources holds the source packages used to build the target toolchain.
type Sources struct {
	Binutils, GCC, LibC, Linux, Rsync *source.SourcePkg
}

// Options describes a base variant.
type Options struct {
	Kind Kind
	// Target is the GNU triplet of the produced environment, e.g.
	// "x86_64-linux-musl".
	Target string
	// KernelArch is the kernel arch name used to install headers, e.g. "x86".
	KernelArch string
	// Build is the GNU triplet of the build machine.
	Build string
	// Languages is the front-end list of the final cross compiler. Empty means
	// "c". A Canadian cross bootstrap sets "c,c++" so the produced native
	// compiler can rebuild itself.
	Languages string

	Sources Sources
}

// Base is a target build environment.
type Base struct {
	// Target is the GNU triplet packages compile for.
	Target string
	// Host is mounted at / and provides the build tools and target compiler.
	Host *bundle.Bundle
	// Sysroot is mounted at /sysroot and provides the target libc and headers.
	Sysroot *bundle.Bundle
	// Toolchain holds the individual cross packages. Callers that build target
	// packages use them as explicit CC, TargetBinUtils, LibC and KernelHeaders
	// dependencies.
	Toolchain *gcc.CrossToolchain
}

// New builds the toolchain for the variant and pairs the host and sysroot
// bundles. The host bundle only contains the common host tools and the cross
// toolchain; niche tools stay out of it so their dependencies do not leak into
// every package. Packages that need a niche tool declare and fill it
// separately, or use a larger bundle defined by the command.
func New(prebuilts *common.HostPrebuiltPkgs, opts Options) (*Base, error) {
	if opts.Target == "" {
		return nil, fmt.Errorf("base: empty target triplet")
	}
	if opts.Build == "" {
		return nil, fmt.Errorf("base: empty build triplet")
	}

	crossOpts := gcc.CrossToolchainOptions{
		Target:     opts.Target,
		KernelArch: opts.KernelArch,
		Build:      opts.Build,
		Languages:  opts.Languages,
		Providers:  []any{prebuilts},
		Binutils:   opts.Sources.Binutils,
		GCC:        opts.Sources.GCC,
		Linux:      opts.Sources.Linux,
		Rsync:      opts.Sources.Rsync,
	}
	switch opts.Kind {
	case GLibC:
		crossOpts.GLibC = opts.Sources.LibC
	case Musl:
		crossOpts.Musl = opts.Sources.LibC
	default:
		return nil, fmt.Errorf("base: unknown libc kind %q", opts.Kind)
	}

	toolchain, err := gcc.NewCrossToolchain(crossOpts)
	if err != nil {
		return nil, err
	}

	version := string(opts.Kind) + "-" + opts.Target
	host := &bundle.Bundle{
		Name:    "base",
		Version: version,
		Packages: []build.Pkg{
			common.HostTools(prebuilts),
			toolchain.Binutils,
			toolchain.GCC,
		},
		CoreUtils: &prebuilts.CoreUtils,
	}
	sysroot := &bundle.Bundle{
		Name:    "sysroot",
		Version: version,
		Packages: []build.Pkg{
			toolchain.LibC,
			toolchain.Headers,
		},
		CoreUtils: &prebuilts.CoreUtils,
	}
	return &Base{
		Target:    opts.Target,
		Host:      host,
		Sysroot:   sysroot,
		Toolchain: toolchain,
	}, nil
}

// Provide implements [build.Provider]. "base" resolves to the host bundle and
// "sysroot" to the sysroot bundle; every other name is looked up in the host.
func (b *Base) Provide(name string) (build.Pkg, bool) {
	switch name {
	case "base":
		return b.Host, true
	case "sysroot":
		return b.Sysroot, true
	}
	return b.Host.Provide(name)
}

// Fill fills pkg's dependencies from the base and, when pkg has an empty
// Target field, sets it to the base target. Packages declare Target explicitly
// so a later compiler such as clang can consume it without changing the base.
func (b *Base) Fill(pkg any) error {
	if err := build.Fill(pkg, b); err != nil {
		return err
	}
	v := reflect.ValueOf(pkg)
	if v.Kind() == reflect.Pointer {
		if v.IsNil() {
			return fmt.Errorf("base: nil package")
		}
		v = v.Elem()
	}
	if v.Kind() != reflect.Struct {
		return nil
	}
	field := v.FieldByName("Target")
	if field.IsValid() && field.Kind() == reflect.String && field.CanSet() && field.String() == "" {
		field.SetString(b.Target)
	}
	return nil
}

var _ build.Provider = (*Base)(nil)
