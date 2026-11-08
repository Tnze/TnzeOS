package glibc

import "github.com/Tnze/TnzeOS/build"

type Options struct {
	KernelHeaders build.Pkg
	KernelVersion string // "X.Y.Z"
}

func NewGLibCPkg(
	host *build.HostBuilder,
	hostCC build.Pkg,
	options Options,
	source build.Pkg,
) build.Pkg {
	pkg := build.NewGNUPkg("glibc", host, source)
	pkg.AddDeps(options.KernelHeaders)
	pkg.AddExtraConfigArgs(
		"--prefix=/usr",
		"--with-sysroot=/sysroot",
		"--enable-kernel="+options.KernelVersion,
	)
	return pkg
}
