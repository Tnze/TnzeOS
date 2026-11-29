package main

import (
	"fmt"
	"reflect"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/pkgs/bzip2"
	"github.com/Tnze/TnzeOS/pkgs/clzip"
	"github.com/Tnze/TnzeOS/pkgs/gnu"
	"github.com/Tnze/TnzeOS/pkgs/gnu/bash"
	"github.com/Tnze/TnzeOS/pkgs/gnu/binutils"
	"github.com/Tnze/TnzeOS/pkgs/gnu/gcc"
	"github.com/Tnze/TnzeOS/pkgs/gnu/glibc"
	"github.com/Tnze/TnzeOS/pkgs/gnu/gmp"
	"github.com/Tnze/TnzeOS/pkgs/gnu/mpc"
	"github.com/Tnze/TnzeOS/pkgs/gnu/mpfr"
	"github.com/Tnze/TnzeOS/pkgs/jinja2"
	"github.com/Tnze/TnzeOS/pkgs/linux"
	"github.com/Tnze/TnzeOS/pkgs/markupsafe"
	"github.com/Tnze/TnzeOS/pkgs/meson"
	"github.com/Tnze/TnzeOS/pkgs/ninja"
	"github.com/Tnze/TnzeOS/pkgs/openssl"
	"github.com/Tnze/TnzeOS/pkgs/perl"
	"github.com/Tnze/TnzeOS/pkgs/pkgconf"
	"github.com/Tnze/TnzeOS/pkgs/python"
	"github.com/Tnze/TnzeOS/pkgs/readline"
	"github.com/Tnze/TnzeOS/pkgs/rsync"
	"github.com/Tnze/TnzeOS/pkgs/source"
	"github.com/Tnze/TnzeOS/pkgs/systemd"
	"github.com/Tnze/TnzeOS/pkgs/zlib"
	"github.com/Tnze/TnzeOS/pkgs/zstd"
)

// publication pairs a package built from source with the prebuilt identity it
// is published under.
type publication struct {
	Built build.Pkg
	As    build.Pkg
}

// Packages is the list of packages the bootstrap builds and publishes.
//
// The `pkg-name`, `pkg-ver` and `pkg-src` tags declare the source tarball of a
// package. [Packages.Fill] turns them into a [source.SourcePkg] and fills the
// dependency fields of every package, so a package only has to be constructed
// with the options that are not derivable from its source or its tags.
type Packages struct {
	// Rsync is an internal build tool for linux-headers and is not published.
	Rsync *rsync.RsyncPkg `pkg-name:"rsync" pkg-ver:"3.5.2" pkg-src:"dl/rsync-3.5.2.tar.gz"`

	// Build tools for systemd. These are internal and are not published.
	Gperf      *gnu.AutoconfPkg          `pkg-name:"gperf" pkg-ver:"3.3" pkg-src:"dl/gperf-3.3.tar.gz"`
	Meson      *meson.MesonPkg           `pkg-name:"meson" pkg-ver:"1.12.1" pkg-src:"dl/meson-1.12.1.tar.gz"`
	Ninja      *ninja.NinjaPkg           `pkg-name:"ninja" pkg-ver:"1.13.2" pkg-src:"dl/ninja-1.13.2.tar.gz"`
	MarkupSafe *markupsafe.MarkupSafePkg `pkg-name:"markupsafe" pkg-ver:"3.0.4" pkg-src:"dl/markupsafe-3.0.4.tar.gz"`
	Jinja2     *jinja2.Jinja2Pkg         `pkg-name:"jinja2" pkg-ver:"3.1.6" pkg-src:"dl/jinja2-3.1.6.tar.gz"`
	PkgConf    *pkgconf.PkgconfPkg       `pkg-name:"pkgconf" pkg-ver:"3.0.11" pkg-src:"dl/pkgconf-3.0.11.tar.xz"`

	LinuxHeaders *linux.HeaderPkg      `pkg-name:"linux" pkg-ver:"7.3.1" pkg-src:"dl/linux-7.3.1.tar.xz"`
	BinUtils     *binutils.BinutilsPkg `pkg-name:"binutils" pkg-ver:"2.47" pkg-src:"dl/binutils-2.47.tar.lz"`
	GMP          *gmp.GMPPkg           `pkg-name:"gmp" pkg-ver:"6.3.0" pkg-src:"dl/gmp-6.3.0.tar.xz"`
	MPFR         *mpfr.MPFRPkg         `pkg-name:"mpfr" pkg-ver:"4.2.2" pkg-src:"dl/mpfr-4.2.2.tar.xz"`
	MPC          *mpc.MPCPkg           `pkg-name:"mpc" pkg-ver:"1.4.0" pkg-src:"dl/mpc-1.4.0.tar.xz"`
	ZLib         *zlib.ZlibPkg         `pkg-name:"zlib" pkg-ver:"1.4" pkg-src:"dl/zlib-1.4.tar.xz"`
	GLibC        *glibc.GLibCPkg       `pkg-name:"glibc" pkg-ver:"2.44" pkg-src:"dl/glibc-2.44.tar.xz"`
	GCC          *gcc.GCCPkg           `pkg-name:"gcc" pkg-ver:"16.2.0" pkg-src:"dl/gcc-16.2.0.tar.xz"`

	Make      *gnu.AutoconfPkg `pkg-name:"make" pkg-ver:"4.4.1" pkg-src:"dl/make-4.4.1.tar.lz"`
	Bash      *bash.BashPkg    `pkg-name:"bash" pkg-ver:"5.3" pkg-src:"dl/bash-5.3.tar.gz"`
	CoreUtils *gnu.AutoconfPkg `pkg-name:"coreutils" pkg-ver:"9.12" pkg-src:"dl/coreutils-9.12.tar.xz"`
	Sed       *gnu.AutoconfPkg `pkg-name:"sed" pkg-ver:"4.10" pkg-src:"dl/sed-4.10.tar.xz"`
	Gawk      *gnu.AutoconfPkg `pkg-name:"gawk" pkg-ver:"5.4.1" pkg-src:"dl/gawk-5.4.1.tar.xz"`
	Grep      *gnu.AutoconfPkg `pkg-name:"grep" pkg-ver:"3.12" pkg-src:"dl/grep-3.12.tar.xz"`
	M4        *gnu.AutoconfPkg `pkg-name:"m4" pkg-ver:"1.4.21" pkg-src:"dl/m4-1.4.21.tar.xz"`
	Bison     *gnu.AutoconfPkg `pkg-name:"bison" pkg-ver:"3.8" pkg-src:"dl/bison-3.8.tar.lz"`
	Tar       *gnu.AutoconfPkg `pkg-name:"tar" pkg-ver:"1.35" pkg-src:"dl/tar-1.35.tar.xz"`
	GZip      *gnu.AutoconfPkg `pkg-name:"gzip" pkg-ver:"1.15" pkg-src:"dl/gzip-1.15.tar.xz"`
	XZ        *gnu.AutoconfPkg `pkg-name:"xz" pkg-ver:"5.6.4" pkg-src:"dl/xz-5.6.4.tar.xz"`
	LZip      *clzip.ClzipPkg  `pkg-name:"clzip" pkg-ver:"1.16" pkg-src:"dl/clzip-1.16.tar.gz"`
	FindUtils *gnu.AutoconfPkg `pkg-name:"findutils" pkg-ver:"4.11.0" pkg-src:"dl/findutils-4.11.0.tar.xz"`
	DiffUtils *gnu.AutoconfPkg `pkg-name:"diffutils" pkg-ver:"3.12" pkg-src:"dl/diffutils-3.12.tar.xz"`

	// Libraries used by Python's optional extension modules.
	LibFFI    *gnu.AutoconfPkg      `pkg-name:"libffi" pkg-ver:"3.8.2" pkg-src:"dl/libffi-3.8.2.tar.gz"`
	NCurses   *gnu.AutoconfPkg      `pkg-name:"ncurses" pkg-ver:"6.6" pkg-src:"dl/ncurses-6.6.tar.gz"`
	Readline  *readline.ReadlinePkg `pkg-name:"readline" pkg-ver:"8.3" pkg-src:"dl/readline-8.3.tar.gz"`
	SQLite    *gnu.AutoconfPkg      `pkg-name:"sqlite" pkg-ver:"3.54.1" pkg-src:"dl/sqlite-autoconf-3540100.tar.gz"`
	BZip2     *bzip2.Bzip2Pkg       `pkg-name:"bzip2" pkg-ver:"1.0.8" pkg-src:"dl/bzip2-1.0.8.tar.gz"`
	Zstd      *zstd.ZstdPkg         `pkg-name:"zstd" pkg-ver:"1.6.0" pkg-src:"dl/zstd-1.6.0.tar.gz"`
	GDBM      *gnu.AutoconfPkg      `pkg-name:"gdbm" pkg-ver:"1.26" pkg-src:"dl/gdbm-1.26.tar.gz"`
	UtilLinux *gnu.AutoconfPkg      `pkg-name:"util-linux" pkg-ver:"2.42" pkg-src:"dl/util-linux-2.42.tar.xz"`
	Perl      *perl.PerlPkg         `pkg-name:"perl" pkg-ver:"5.44.0" pkg-src:"dl/perl-5.44.0.tar.gz"`
	OpenSSL   *openssl.OpenSSLPkg   `pkg-name:"openssl" pkg-ver:"4.1.0" pkg-src:"dl/openssl-4.1.0.tar.gz"`

	Python *python.PythonPkg `pkg-name:"python" pkg-ver:"3.15.2" pkg-src:"dl/Python-3.15.2.tar.xz"`

	Systemd *systemd.SystemdPkg `pkg-name:"systemd" pkg-ver:"262.2" pkg-src:"dl/systemd-262.2.tar.gz"`
}

// newPackages constructs the package list with the options that are not
// derivable from the source tarball. Everything else is filled by
// [Packages.Fill].
func newPackages() *Packages {
	configure := func(args ...string) *gnu.AutoconfPkg {
		return &gnu.AutoconfPkg{ConfigureArgs: args}
	}
	nls := []string{"--prefix=/usr", "--disable-nls"}
	p := &Packages{
		Rsync:        &rsync.RsyncPkg{},
		Gperf:        configure("--prefix=/usr"),
		Meson:        &meson.MesonPkg{},
		Ninja:        &ninja.NinjaPkg{},
		MarkupSafe:   &markupsafe.MarkupSafePkg{},
		Jinja2:       &jinja2.Jinja2Pkg{},
		PkgConf:      &pkgconf.PkgconfPkg{},
		LinuxHeaders: &linux.HeaderPkg{Arch: "x86"},
		BinUtils:     &binutils.BinutilsPkg{},
		GMP:          &gmp.GMPPkg{},
		MPFR:         &mpfr.MPFRPkg{},
		MPC:          &mpc.MPCPkg{},
		ZLib:         &zlib.ZlibPkg{},
		GLibC:        &glibc.GLibCPkg{LibDir: "/usr/lib64"},
		GCC:          &gcc.GCCPkg{},
		Make:         configure("--prefix=/usr"),
		Bash:         &bash.BashPkg{},
		CoreUtils:    configure(nls...),
		Sed:          configure(nls...),
		Gawk:         configure(nls...),
		Grep:         configure(nls...),
		M4:           configure(nls...),
		Bison:        configure(nls...),
		Tar:          configure(nls...),
		GZip:         configure(nls...),
		XZ:           configure("--prefix=/usr", "--disable-nls", "--disable-doc"),
		LZip:         &clzip.ClzipPkg{},
		FindUtils:    configure(nls...),
		DiffUtils:    configure(nls...),
		LibFFI:       configure("--prefix=/usr"),
		NCurses:      configure("--prefix=/usr", "--with-shared", "--disable-widec"),
		Readline:     &readline.ReadlinePkg{},
		SQLite:       configure("--prefix=/usr"),
		BZip2:        &bzip2.Bzip2Pkg{},
		Zstd:         &zstd.ZstdPkg{},
		GDBM:         configure("--prefix=/usr", "--enable-libgdbm-compat"),
		UtilLinux: configure("--prefix=/usr", "--libdir=/usr/lib", "--bindir=/usr/bin",
			"--sbindir=/usr/sbin", "--disable-all-programs", "--enable-libuuid"),
		Perl:    &perl.PerlPkg{},
		OpenSSL: &openssl.OpenSSLPkg{},
		Python:  &python.PythonPkg{},
		Systemd: &systemd.SystemdPkg{},
	}

	// These libraries are new to the bootstrap and have no usable prebuilt
	// counterpart yet, so the packages built here use the versions from this
	// run instead of resolving them through the prebuilt provider.
	p.Readline.NCurses = p.NCurses
	p.OpenSSL.Perl = p.Perl
	p.Python.LibFFI = p.LibFFI
	p.Python.NCurses = p.NCurses
	p.Python.Readline = p.Readline
	p.Python.SQLite = p.SQLite
	p.Python.BZip2 = p.BZip2
	p.Python.Zstd = p.Zstd
	p.Python.GDBM = p.GDBM
	p.Python.UtilLinux = p.UtilLinux
	p.Python.OpenSSL = p.OpenSSL
	p.Systemd.PkgConf = p.PkgConf
	return p
}

// Fill gives every package a source tree built from its tags and resolves its
// dependency fields.
//
// The prebuilt toolchain is the primary provider, so packages link against the
// host tools that are already installed instead of the packages built here.
// The list itself is also a provider, so internal packages that have no
// prebuilt counterpart (rsync) can be resolved by name.
func (p *Packages) Fill(prebuilts *HostPrebuiltPkgs) error {
	if err := p.fillSources(prebuilts); err != nil {
		return err
	}
	for _, pkg := range p.all() {
		if err := build.Fill(pkg, prebuilts, p); err != nil {
			return fmt.Errorf("fill %s: %w", pkg.Descriptor().Name, err)
		}
	}
	return nil
}

// fillSources creates a [source.SourcePkg] from the `pkg-*` tags of every
// package field and assigns it to the package's Source field.
func (p *Packages) fillSources(prebuilts *HostPrebuiltPkgs) error {
	v := reflect.ValueOf(p).Elem()
	for i := 0; i < v.NumField(); i++ {
		field := v.Type().Field(i)
		if !field.IsExported() {
			continue
		}
		name := field.Tag.Get("pkg-name")
		version := field.Tag.Get("pkg-ver")
		path := field.Tag.Get("pkg-src")
		if name == "" || version == "" || path == "" {
			continue
		}

		pkg, ok := reflect.TypeAssert[build.Pkg](v.Field(i))
		if !ok {
			return fmt.Errorf("%s: pkg-* tags on a non-package field", field.Name)
		}
		src := &source.SourcePkg{Name: name, Version: version, Path: path}
		if err := build.Fill(src, prebuilts); err != nil {
			return fmt.Errorf("fill source %s: %w", name, err)
		}
		if err := setSource(pkg, src); err != nil {
			return fmt.Errorf("%s: %w", field.Name, err)
		}
	}
	return nil
}

// all returns every package in the list.
func (p *Packages) all() []build.Pkg {
	v := reflect.ValueOf(p).Elem()
	pkgs := make([]build.Pkg, 0, v.NumField())
	for _, field := range v.Fields() {
		if pkg, ok := reflect.TypeAssert[build.Pkg](field); ok {
			pkgs = append(pkgs, pkg)
		}
	}
	return pkgs
}

func setSource(pkg build.Pkg, src *source.SourcePkg) error {
	v := reflect.ValueOf(pkg)
	if v.Kind() != reflect.Pointer || v.IsNil() {
		return fmt.Errorf("%T is not a package struct pointer", pkg)
	}
	field := v.Elem().FieldByName("Source")
	if !field.IsValid() || field.Type() != reflect.TypeFor[*source.SourcePkg]() {
		return fmt.Errorf("%T has no Source *source.SourcePkg field", pkg)
	}
	if !field.IsNil() {
		return fmt.Errorf("%T already has a source", pkg)
	}
	field.Set(reflect.ValueOf(src))
	return nil
}

// publications pairs every published package with the prebuilt identity it is
// published under. The archive renames each built tree accordingly.
func (p *Packages) publications(prebuilts *HostPrebuiltPkgs) []publication {
	return []publication{
		{Built: p.LinuxHeaders, As: &prebuilts.LinuxHeaders},
		{Built: p.BinUtils, As: &prebuilts.BinUtils},
		{Built: p.GMP, As: &prebuilts.GMP},
		{Built: p.MPFR, As: &prebuilts.MPFR},
		{Built: p.MPC, As: &prebuilts.MPC},
		{Built: p.ZLib, As: &prebuilts.ZLib},
		{Built: p.GLibC, As: &prebuilts.GLibC},
		{Built: p.GCC, As: &prebuilts.GCC},
		{Built: p.Make, As: &prebuilts.Make},
		{Built: p.Bash, As: &prebuilts.Bash},
		{Built: p.CoreUtils, As: &prebuilts.CoreUtils},
		{Built: p.Sed, As: &prebuilts.Sed},
		{Built: p.Gawk, As: &prebuilts.Awk},
		{Built: p.Grep, As: &prebuilts.Grep},
		{Built: p.M4, As: &prebuilts.M4},
		{Built: p.Bison, As: &prebuilts.Bison},
		{Built: p.Tar, As: &prebuilts.Tar},
		{Built: p.GZip, As: &prebuilts.GZip},
		{Built: p.XZ, As: &prebuilts.XZ},
		{Built: p.LZip, As: &prebuilts.LZip},
		{Built: p.FindUtils, As: &prebuilts.FindUtils},
		{Built: p.DiffUtils, As: &prebuilts.DiffUtils},
		{Built: p.LibFFI, As: &prebuilts.LibFFI},
		{Built: p.NCurses, As: &prebuilts.NCurses},
		{Built: p.Readline, As: &prebuilts.Readline},
		{Built: p.SQLite, As: &prebuilts.SQLite},
		{Built: p.BZip2, As: &prebuilts.BZip2},
		{Built: p.Zstd, As: &prebuilts.Zstd},
		{Built: p.GDBM, As: &prebuilts.GDBM},
		{Built: p.UtilLinux, As: &prebuilts.UtilLinux},
		{Built: p.Perl, As: &prebuilts.Perl},
		{Built: p.OpenSSL, As: &prebuilts.OpenSSL},
		{Built: p.Python, As: &prebuilts.Python},
		{Built: p.Systemd, As: &prebuilts.Systemd},
	}
}
