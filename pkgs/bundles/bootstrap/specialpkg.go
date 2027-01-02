package bootstrap

import (
	"github.com/Tnze/TnzeOS/build"
)

// NewNativeToolchain wraps an installed host-native compiler package (the
// prebuilt GCC) into a toolchain bundle serving one triplet.
func NewNativeToolchain(pkg build.Pkg, triplet string, runtimeDeps ...build.Pkg) build.ToolchainBundle {
	return &nativeToolchain{Pkg: pkg, triplet: triplet, runtimeDeps: runtimeDeps}
}

type nativeToolchain struct {
	build.Pkg
	triplet     string
	runtimeDeps []build.Pkg
}

// NewNativeBinUtils wraps an installed host-native binutils package into a
// [build.BinUtilsPkg].
func NewNativeBinUtils(pkg build.Pkg, triplet string) build.BinUtilsPkg {
	return &nativeBinUtils{Pkg: pkg, triplet: triplet}
}

type nativeBinUtils struct {
	build.Pkg
	triplet string
}

// Target implements [build.BinUtilsPkg].
func (n *nativeBinUtils) Target() string { return n.triplet }

// ToolPrefix implements [build.BinUtilsPkg]. Host-native binutils installs
// unprefixed tools.
func (n *nativeBinUtils) ToolPrefix() string { return "" }

// LookupToolchain implements [build.ToolchainBundle]
func (n *nativeToolchain) LookupToolchain(triplet string) (build.Toolchain, bool) {
	if triplet != n.triplet {
		return build.Toolchain{}, false
	}
	prefix := triplet + "-"
	return build.Toolchain{
		ToolchainBundle: n,
		Triple:          triplet,
		CC:              prefix + "gcc",
		CXX:             prefix + "g++",
		CPP:             "cpp",
		AR:              prefix + "gcc-ar",
		AS:              "as",
		RANLIB:          prefix + "gcc-ranlib",
		RuntimeDeps:     n.runtimeDeps,
	}, true
}

func NewPythonPkg(pkg build.Pkg, name string) build.PythonPkg {
	return &pyPkg{Pkg: pkg, PythonName: name}
}

type pyPkg struct {
	build.Pkg
	PythonName string
}

// Python implements [build.PythonPkg]
func (p *pyPkg) Python() string { return p.PythonName }
