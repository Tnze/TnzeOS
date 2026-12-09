package openssl

import (
	"fmt"
	"path/filepath"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/build/source"
)

const Version = "4.1.0"

// https://www.openssl.org/source/openssl-4.1.0.tar.gz

// OpenSSLPkg builds OpenSSL. The _ssl and _hashlib extension modules of Python
// link against it.
type OpenSSLPkg struct {
	Source build.Pkg `dep-type:"input"`

	Bash      build.Pkg `dep-type:"build" dep-name:"bash"`
	CoreUtils build.Pkg `dep-type:"build" dep-name:"coreutils"`
	DiffUtils build.Pkg `dep-type:"build" dep-name:"diffutils"`
	FindUtils build.Pkg `dep-type:"build" dep-name:"findutils"`
	UtilLinux build.Pkg `dep-type:"build" dep-name:"util-linux"`

	GAwk build.Pkg `dep-type:"build" dep-name:"gawk"`
	Grep build.Pkg `dep-type:"build" dep-name:"grep"`
	Sed  build.Pkg `dep-type:"build" dep-name:"sed"`

	// Perl runs OpenSSL's Configure script.
	Perl build.Pkg `dep-type:"build" dep-name:"perl"`

	CC       build.Pkg         `dep-type:"build" dep-name:"gcc|clang"`
	BinUtils build.BinUtilsPkg `dep-type:"build" dep-name:"binutils"`
	Make     build.Pkg         `dep-type:"build" dep-name:"make"`

	LibC build.Pkg `dep-type:"runtime" dep-name:"glibc|musl"`

	Target, CrossCompilePrefix string
}

func FromSource(hostPkgs, targetPkgs build.PkgProvider, sourceManager *source.SourceManager, target string) (*OpenSSLPkg, error) {
	source, err := sourceManager.Fetch("openssl")
	if err != nil {
		return nil, fmt.Errorf("failed to fetch source code for openssl: %w", err)
	}

	var pkg OpenSSLPkg
	pkg.Source = source
	pkg.Target = Target(target)

	if err := build.FillDeps(hostPkgs, targetPkgs, &pkg); err != nil {
		return nil, fmt.Errorf("failed to fill dependencies for openssl: %w", err)
	}

	pkg.CrossCompilePrefix = pkg.BinUtils.Target() + "-"

	return &pkg, nil
}

func Target(arch string) string {
	switch arch {
	case "arm64":
		return "linux-aarch64"
	case "x86_64", "amd64":
		return "linux-x86_64"
	default:
		panic("unsupported arch " + arch)
	}
}

// Descriptor implements [build.Pkg].
func (o *OpenSSLPkg) Descriptor() *build.PkgDesc {
	desc := build.Descriptor("openssl", o.Source.Descriptor().Version, build.CategoryDefault, o)
	return desc
}

// Evaluate implements [build.Pkg].
func (o *OpenSSLPkg) Evaluate(ctx build.BuildContext) error {
	src, err := ctx.Input(build.OutputPath(o.Source))
	if err != nil {
		return err
	}

	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	ctx.SetEnv("LD_LIBRARY_PATH", "/usr/lib64:/usr/lib")
	ctx.SetEnv("MAKEFLAGS", "--jobserver-auth=fifo:"+ctx.JobServer())

	// OpenSSL's mkerr.pl derives its state file name with s/.ec/.txt/, which
	// matches the first ".ec" anywhere in the path. Build from a stable copy so
	// a package hash containing "3ec" cannot corrupt that path.
	const workSrc = "source"
	if err := ctx.Run("cp", "-a", src, workSrc); err != nil {
		return err
	}

	// Configure records SRCDIR verbatim in the generated Makefile. Use an
	// absolute path so the relative source mount also works from recursive
	// make invocations, and so generated files stay in the writable build dir.
	src = filepath.Join(ctx.WorkDir(), workSrc)

	cmdline := []string{
		filepath.Join(src, "Configure"),
		o.Target,
		"--cross-compile-prefix=" + o.CrossCompilePrefix,
		"--prefix=/usr",
		"--openssldir=/etc/ssl",
		"--libdir=lib",
	}
	if err := ctx.Run(cmdline...); err != nil {
		return err
	}
	if err := ctx.Run("make"); err != nil {
		return err
	}
	return ctx.Run("make", "install_sw", "DESTDIR="+ctx.Output())
}

var _ build.Pkg = (*OpenSSLPkg)(nil)
