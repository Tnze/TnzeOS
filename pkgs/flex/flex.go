package flex

import "github.com/Tnze/TnzeOS/build"

// https://github.com/westes/flex/releases/download/v2.6.4/flex-2.6.4.tar.lz

func NewFlexPkg(
	host *build.HostBuilder,
	hostCC, hostMake build.Pkg,
	source build.Pkg,
) build.Pkg {
	pkg := build.NewGNUPkg("flex", host, source)
	pkg.AddHostDeps(hostCC, hostMake)
	pkg.AddExtraConfigArgs("--prefix=/usr", "--with-sysroot=/sysroot")
	return pkg
}
