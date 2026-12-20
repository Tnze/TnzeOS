package base

import (
	"iter"
	"reflect"

	"github.com/Tnze/TnzeOS/build"
)

// Bundle has base packages for 2 purpose:
//  1. As a basic build environment running on build host.
//     To simplify packages' build time dependencies definition.
//  2. As a basic runtime environment on target system.
//     To simplify final rootfs definition.
type Bundle struct {
	LibC build.Pkg `dep-type:"runtime" dep-name:"glibc|musl"`

	Bash build.Pkg `dep-type:"runtime" dep-name:"bash"`
	GAwk build.Pkg `dep-type:"runtime" dep-name:"gawk"`
	Grep build.Pkg `dep-type:"runtime" dep-name:"grep"`
	Sed  build.Pkg `dep-type:"runtime" dep-name:"sed"`

	HostBinUtils build.Pkg `dep-type:"runtime" dep-name:"binutils"`
	BinUtils     build.Pkg `dep-type:"runtime"`
	CoreUtils    build.Pkg `dep-type:"runtime" dep-name:"coreutils"`
	DiffUtils    build.Pkg `dep-type:"runtime" dep-name:"diffutils"`
	FindUtils    build.Pkg `dep-type:"runtime" dep-name:"findutils"`
	UtilLinux    build.Pkg `dep-type:"runtime" dep-name:"util-linux"`

	HostCC build.Pkg `dep-type:"runtime" dep-name:"gcc|clang"`
	CC     build.Pkg `dep-type:"runtime"`
	Make   build.Pkg `dep-type:"runtime" dep-name:"make"`
	M4     build.Pkg `dep-type:"runtime" dep-name:"m4"`
	Bison  build.Pkg `dep-type:"runtime" dep-name:"bison"`
	Python build.Pkg `dep-type:"runtime" dep-name:"python"`
}

type LibC int

const (
	LibCGlibC LibC = iota
	LibCMusl
)

type CToolchain int

const (
	CToolchainGNU CToolchain = iota
	CToolchainLLVM
)

type Options struct {
	LibC
	CToolchain
}

// Descriptor implements [build.Pkg].
func (b *Bundle) Descriptor() *build.PkgDesc {
	return build.Descriptor("base", "1.0.0", build.CategoryDefault, b)
}

// Evaluate implements [build.Pkg].
func (b *Bundle) Evaluate(ctx build.BuildContext) error {
	return nil
}

// AllPkgs implements [build.PkgProvider].
func (b *Bundle) AllPkgs() iter.Seq[build.Pkg] {
	return func(yield func(build.Pkg) bool) {
		for _, pkg := range reflect.ValueOf(b).Elem().Fields() {
			pkg, ok := reflect.TypeAssert[build.Pkg](pkg)
			if !ok {
				continue
			}
			if !yield(pkg) {
				break
			}
		}
	}
}

var _ build.PkgProvider = (*Bundle)(nil)
var _ build.Pkg = (*Bundle)(nil)

type BundleOptions struct {
	Arch string
}
