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
}

// OpenSSLPkg builds OpenSSL. The _ssl and _hashlib extension modules of Python
// link against it.
type OpenSSLPkg struct {
	Source  *source.SourcePkg `dep-type:"input"`
	Base    build.Pkg         `dep-type:"build" dep-name:"base"`
	Sysroot build.Pkg         `dep-type:"sysroot" dep-name:"sysroot"`

	Name string

	// Target is the GNU triplet to build for. Empty means native.
	Target string
	// Build is the GNU triplet of the build machine for a Canadian cross.
	Build string
}

// Descriptor implements [build.Pkg].
func (o *OpenSSLPkg) Descriptor() *build.PkgDesc {
	name := o.Name
	if name == "" {
		name = "openssl"
	}
	desc := build.Descriptor(name, o.Source.Version, build.CategoryDefault, o)
	desc.Config = strings.Join(configureArgs, " ") + " " + o.Target + " " + o.Build
	return desc
}

// opensslTarget maps a GNU triplet to the OpenSSL configure target name. It
// returns "" for an unknown triplet, which makes Configure autodetect.
func opensslTarget(triplet string) string {
	arch, _, _ := strings.Cut(triplet, "-")
	switch arch {
	case "x86_64":
		return "linux-x86_64"
	case "aarch64":
		return "linux-aarch64"
	case "riscv64":
		return "linux64-riscv64"
	case "i686":
		return "linux-x86"
	case "arm", "armv7l":
		return "linux-armv4"
	default:
		return ""
	}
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

	args := []string{"perl", filepath.Join(src, "Configure")}
	if o.Target != "" {
		// OpenSSL names its targets explicitly and applies a tool prefix for
		// cross builds. Configure still runs with the build machine's perl.
		if name := opensslTarget(o.Target); name != "" {
			args = append(args, name)
		}
		args = append(args, "--cross-compile-prefix="+o.Target+"-")
	}
	args = append(args, configureArgs...)
	if err := ctx.Run(args...); err != nil {
		return err
	}
	if err := ctx.Run("make"); err != nil {
		return err
	}
	return ctx.Run("make", "install_sw", "DESTDIR="+ctx.Output())
}

var _ build.Pkg = (*OpenSSLPkg)(nil)
