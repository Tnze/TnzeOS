package rsync

import "github.com/Tnze/TnzeOS/build"

type Options struct {
	DisableOpenSSL          bool
	DisableXXHash           bool
	DisableZSTD, DisableLZ4 bool
	DisableIDN              bool
}

func NewRsyncPkg(
	host *build.HostBuilder,
	hostCC, hostMake build.Pkg,
	source build.Pkg, options Options,
) build.Pkg {
	pkg := build.NewGNUPkg("rsync", host, source)
	pkg.AddHostDeps(hostCC, hostMake)
	if options.DisableOpenSSL {
		pkg.AddExtraConfigArgs("--disable-openssl")
	}
	if options.DisableXXHash {
		pkg.AddExtraConfigArgs("--disable-xxhash")
	}
	if options.DisableZSTD {
		pkg.AddExtraConfigArgs("--disable-zstd")
	}
	if options.DisableLZ4 {
		pkg.AddExtraConfigArgs("--disable-lz4")
	}
	if options.DisableIDN {
		pkg.AddExtraConfigArgs("--disable-idn")
	}
	return pkg
}
