package m4

import "github.com/Tnze/TnzeOS/build"

func NewM4Pkg(
	host *build.HostBuilder,
	hostCC, hostMake build.Pkg,
	source build.Pkg,
) build.Pkg {
	pkg := build.NewGNUPkg("m4", host, source)
	pkg.AddHostDeps(hostCC, hostMake)
	pkg.AddExtraConfigArgs("--prefix=/usr", "--with-sysroot=/sysroot")
	return pkg
}
