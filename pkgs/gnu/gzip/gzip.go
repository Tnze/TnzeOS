package gzip

import "github.com/Tnze/TnzeOS/build"

func NewGZipPkg(
	host *build.HostBuilder,
	hostCC, hostMake build.Pkg,
	source build.Pkg,
) build.Pkg {
	pkg := build.NewGNUPkg("gzip", host, source)
	pkg.AddHostDeps(hostCC, hostMake)
	pkg.AddExtraConfigArgs(
		"--prefix=/usr",
		"--with-sysroot=/sysroot",
	)
	return pkg
}
