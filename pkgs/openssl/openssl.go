package openssl

import (
	"path/filepath"
	"strings"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/pkgs/source"
)

const Version = "4.1.0"

// https://www.openssl.org/source/openssl-4.1.0.tar.gz

// configureArgs are the arguments for OpenSSL's Configure script.
var configureArgs = []string{
	"--prefix=/usr",
	"--openssldir=/etc/ssl",
	"--libdir=lib",
	"shared",
	"no-tests",
	"no-docs",
}

// OpenSSLPkg builds OpenSSL for the host platform. The _ssl and _hashlib
// extension modules of Python link against it.
type OpenSSLPkg struct {
	Source *source.SourcePkg `dep-type:"input"`

	Shell     build.Pkg `dep-type:"build" dep-name:"bash|sh"`
	CoreUtils build.Pkg `dep-type:"build" dep-name:"coreutils"`
	Sed       build.Pkg `dep-type:"build" dep-name:"sed"`
	Grep      build.Pkg `dep-type:"build" dep-name:"grep"`
	Awk       build.Pkg `dep-type:"build" dep-name:"gawk|awk"`
	M4        build.Pkg `dep-type:"build" dep-name:"m4"`
	DiffUtils build.Pkg `dep-type:"build" dep-name:"diffutils"`
	FindUtils build.Pkg `dep-type:"build" dep-name:"findutils"`
	Tar       build.Pkg `dep-type:"build" dep-name:"tar"`

	CC       build.Pkg `dep-type:"build" dep-name:"gcc|cc"`
	BinUtils build.Pkg `dep-type:"build" dep-name:"binutils"`
	Make     build.Pkg `dep-type:"build" dep-name:"make"`

	LibC build.Pkg `dep-type:"runtime" dep-name:"glibc|musl"`
	// Perl runs OpenSSL's Configure script.
	Perl build.Pkg `dep-type:"build" dep-name:"perl"`

	Name string
}

// Descriptor implements [build.Pkg].
func (o *OpenSSLPkg) Descriptor() *build.PkgDesc {
	name := o.Name
	if name == "" {
		name = "openssl"
	}
	desc := build.Descriptor(name, o.Source.Version, build.CategoryDefault, o)
	desc.Config = strings.Join(configureArgs, " ")
	return desc
}

// Evaluate implements [build.Pkg].
func (o *OpenSSLPkg) Evaluate(ctx build.BuildContext) error {
	src, err := o.Source.Input(ctx)
	if err != nil {
		return err
	}
	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	ctx.SetEnv("LD_LIBRARY_PATH", "/usr/lib64:/usr/lib")
	ctx.SetEnv("MAKEFLAGS", "--jobserver-auth=fifo:"+ctx.JobServer())

	args := append([]string{"perl", filepath.Join(src, "Configure")}, configureArgs...)
	if err := ctx.Run(args...); err != nil {
		return err
	}
	if err := ctx.Run("make"); err != nil {
		return err
	}
	return ctx.Run("make", "install_sw", "DESTDIR="+ctx.Output())
}

var _ build.Pkg = (*OpenSSLPkg)(nil)
