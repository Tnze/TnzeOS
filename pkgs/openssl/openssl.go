package openssl

import (
	"errors"
	"fmt"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/build/source"
)

// https://www.openssl.org/source/openssl-4.1.0.tar.gz

// OpenSSLPkg builds OpenSSL. The _ssl and _hashlib extension modules of Python
// link against it.
type OpenSSLPkg struct {
	Source build.Pkg

	Bash      build.Pkg
	CoreUtils build.Pkg
	DiffUtils build.Pkg
	FindUtils build.Pkg
	UtilLinux build.Pkg

	GAwk build.Pkg
	Grep build.Pkg
	Sed  build.Pkg

	// Perl runs OpenSSL's Configure script.
	Perl build.Pkg

	CC       build.Pkg
	BinUtils build.BinUtilsPkg
	Make     build.Pkg

	LibC build.Pkg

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

	if err := errors.Join(
		build.Assign(&pkg.Bash, hostPkgs, "bash"),
		build.Assign(&pkg.CoreUtils, hostPkgs, "coreutils"),
		build.Assign(&pkg.DiffUtils, hostPkgs, "diffutils"),
		build.Assign(&pkg.FindUtils, hostPkgs, "findutils"),
		build.Assign(&pkg.UtilLinux, hostPkgs, "util-linux"),
		build.Assign(&pkg.GAwk, hostPkgs, "gawk"),
		build.Assign(&pkg.Grep, hostPkgs, "grep"),
		build.Assign(&pkg.Sed, hostPkgs, "sed"),
		build.Assign(&pkg.Perl, hostPkgs, "perl"),
		build.Assign(&pkg.CC, hostPkgs, "gcc|clang"),
		build.Assign(&pkg.BinUtils, hostPkgs, "binutils"),
		build.Assign(&pkg.Make, hostPkgs, "make"),
		build.Assign(&pkg.LibC, targetPkgs, "glibc|musl"),
	); err != nil {
		return nil, fmt.Errorf("failed to fill dependencies for openssl: %w", err)
	}

	pkg.CrossCompilePrefix = pkg.BinUtils.ToolPrefix()

	return &pkg, nil
}

// Target maps a Go architecture name or a -arch alias to the OpenSSL
// Configure target name for Linux. The accepted aliases follow the gnu
// triplet helpers: an empty arch maps to the host architecture, and the
// names are case-insensitive. Target names are taken from OpenSSL's
// Configurations/10-main.conf.
func Target(arch string) string {
	if arch == "" {
		arch = runtime.GOARCH
	}
	switch strings.ToLower(arch) {
	case "arm64", "aarch64":
		return "linux-aarch64"
	case "arm", "armv4", "armv5", "armv6", "armv6l", "armv7", "armv7l":
		// linux-armv4 dispatches to the crypto of the running CPU.
		return "linux-armv4"
	case "x86_64", "amd64", "x86-64", "x86":
		return "linux-x86_64"
	case "x32":
		return "linux-x32"
	case "386", "i386", "i486", "i586", "i686":
		return "linux-x86"
	case "riscv64", "riscv":
		return "linux64-riscv64"
	case "riscv32":
		return "linux32-riscv32"
	case "loong64", "loongarch64":
		return "linux64-loongarch64"
	case "ppc64le":
		return "linux-ppc64le"
	case "ppc64":
		return "linux-ppc64"
	case "ppc":
		return "linux-ppc"
	case "s390x":
		return "linux64-s390x"
	// Big-endian MIPS only. The little-endian variants (mipsle, mips64le)
	// need -EL and __MIPSEL__ handling that these targets do not set up.
	case "mips":
		return "linux-mips32"
	case "mips64":
		return "linux64-mips64"
	case "sparc64", "sparcv9":
		return "linux64-sparcv9"
	case "sparc", "sparcv8":
		return "linux-sparcv8"
	case "alpha":
		return "linux-alpha-gcc"
	case "ia64":
		return "linux-ia64"
	default:
		panic("unsupported arch " + arch)
	}
}

// Name implements [build.Pkg].
func (o *OpenSSLPkg) Name() string { return "openssl" }

// Version implements [build.Pkg].
func (o *OpenSSLPkg) Version() string { return o.Source.Version() }

// Category implements [build.Pkg].
func (o *OpenSSLPkg) Category() build.PkgCategory { return build.CategoryDefault }

// Evaluate implements [build.Pkg].
func (o *OpenSSLPkg) Evaluate(ctx build.BuildContext) error {
	ctx.InstallBuild(o.Bash)
	ctx.InstallBuild(o.CoreUtils)
	ctx.InstallBuild(o.DiffUtils)
	ctx.InstallBuild(o.FindUtils)
	ctx.InstallBuild(o.UtilLinux)
	ctx.InstallBuild(o.GAwk)
	ctx.InstallBuild(o.Grep)
	ctx.InstallBuild(o.Sed)
	ctx.InstallBuild(o.Perl)
	ctx.InstallBuild(o.CC)
	ctx.InstallBuild(o.BinUtils)
	ctx.InstallBuild(o.Make)
	ctx.InstallSysroot(o.LibC)

	src, err := ctx.InputPkg(o.Source, "source")
	if err != nil {
		return err
	}

	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	ctx.SetEnv("MAKEFLAGS", "--jobserver-auth=fifo:"+ctx.JobServer())

	// OpenSSL's mkerr.pl derives its state file name with s/.ec/.txt/, which
	// matches the first ".ec" anywhere in the path. Build from a stable copy
	// under a hash-free name so no package hash can corrupt that path, and so
	// the copy does not collide with the read-only source mount.
	const workSrc = "src"
	if err := ctx.Run("copy-src", "cp", "-a", src, workSrc); err != nil {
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
	if err := ctx.Run("configure", cmdline...); err != nil {
		return err
	}
	if err := ctx.Run("make", "make"); err != nil {
		return err
	}
	return ctx.Run("make-install", "make", "install_sw", "DESTDIR="+ctx.Output())
}

var _ build.Pkg = (*OpenSSLPkg)(nil)
