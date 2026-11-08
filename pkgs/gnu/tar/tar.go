package tar

import "github.com/Tnze/TnzeOS/build"

func NewTarPkg(
	host *build.HostBuilder,
	hostCC, hostMake build.Pkg,
	source build.Pkg,
) build.Pkg {
	pkg := build.NewGNUPkg("tar", host, source)
	pkg.AddHostDeps(hostCC, hostMake)
	pkg.AddExtraConfigArgs("--prefix=/usr", "--with-sysroot=/sysroot")
	return pkg
}
