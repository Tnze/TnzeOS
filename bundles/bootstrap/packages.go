package bootstrap

import (
	"fmt"
	"reflect"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/bundles/common"
	"github.com/Tnze/TnzeOS/pkgs/bzip2"
	"github.com/Tnze/TnzeOS/pkgs/clzip"
	"github.com/Tnze/TnzeOS/pkgs/gnu/bash"
	"github.com/Tnze/TnzeOS/pkgs/gnu/binutils"
	"github.com/Tnze/TnzeOS/pkgs/gnu/bison"
	"github.com/Tnze/TnzeOS/pkgs/gnu/coreutils"
	"github.com/Tnze/TnzeOS/pkgs/gnu/diffutils"
	"github.com/Tnze/TnzeOS/pkgs/gnu/findutils"
	"github.com/Tnze/TnzeOS/pkgs/gnu/gawk"
	"github.com/Tnze/TnzeOS/pkgs/gnu/gcc"
	"github.com/Tnze/TnzeOS/pkgs/gnu/gdbm"
	"github.com/Tnze/TnzeOS/pkgs/gnu/glibc"
	"github.com/Tnze/TnzeOS/pkgs/gnu/gmp"
	"github.com/Tnze/TnzeOS/pkgs/gnu/grep"
	"github.com/Tnze/TnzeOS/pkgs/gnu/gzip"
	"github.com/Tnze/TnzeOS/pkgs/gnu/libffi"
	"github.com/Tnze/TnzeOS/pkgs/gnu/m4"
	makepkg "github.com/Tnze/TnzeOS/pkgs/gnu/make"
	"github.com/Tnze/TnzeOS/pkgs/gnu/mpc"
	"github.com/Tnze/TnzeOS/pkgs/gnu/mpfr"
	"github.com/Tnze/TnzeOS/pkgs/gnu/ncurses"
	"github.com/Tnze/TnzeOS/pkgs/gnu/sed"
	"github.com/Tnze/TnzeOS/pkgs/gnu/sqlite"
	"github.com/Tnze/TnzeOS/pkgs/gnu/tar"
	utillinux "github.com/Tnze/TnzeOS/pkgs/gnu/util-linux"
	"github.com/Tnze/TnzeOS/pkgs/linux"
	"github.com/Tnze/TnzeOS/pkgs/openssl"
	"github.com/Tnze/TnzeOS/pkgs/perl"
	"github.com/Tnze/TnzeOS/pkgs/python"
	"github.com/Tnze/TnzeOS/pkgs/readline"
	"github.com/Tnze/TnzeOS/pkgs/rsync"
	"github.com/Tnze/TnzeOS/pkgs/source"
	"github.com/Tnze/TnzeOS/pkgs/xz"
	"github.com/Tnze/TnzeOS/pkgs/zlib"
	"github.com/Tnze/TnzeOS/pkgs/zstd"
)

// Publication pairs a package built from source with the prebuilt identity it
// is published under.
type Publication struct {
	Built build.Pkg
	As    build.Pkg
}

// Packages is the list of packages the bootstrap builds and publishes.
//
// The `pkg-name`, `pkg-ver` and `pkg-src` tags declare the source tarball of a
// package. [Packages.Fill] turns them into a [source.SourcePkg] and fills the
// dependency fields of every package.
type Packages struct {
	// Rsync is an internal build tool for linux-headers and is not published.
	Rsync *rsync.RsyncPkg `pkg-name:"rsync" pkg-ver:"3.5.2" pkg-src:"dl/rsync-3.5.2.tar.gz"`

	LinuxHeaders *linux.HeaderPkg      `pkg-name:"linux" pkg-ver:"7.3.1" pkg-src:"dl/linux-7.3.1.tar.xz"`
	BinUtils     *binutils.BinutilsPkg `pkg-name:"binutils" pkg-ver:"2.47" pkg-src:"dl/binutils-2.47.tar.lz"`
	GMP          *gmp.GMPPkg           `pkg-name:"gmp" pkg-ver:"6.3.0" pkg-src:"dl/gmp-6.3.0.tar.xz"`
	MPFR         *mpfr.MPFRPkg         `pkg-name:"mpfr" pkg-ver:"4.2.2" pkg-src:"dl/mpfr-4.2.2.tar.xz"`
	MPC          *mpc.MPCPkg           `pkg-name:"mpc" pkg-ver:"1.4.0" pkg-src:"dl/mpc-1.4.0.tar.xz"`
	ZLib         *zlib.ZlibPkg         `pkg-name:"zlib" pkg-ver:"1.4" pkg-src:"dl/zlib-1.4.tar.xz"`
	GLibC        *glibc.GLibCPkg       `pkg-name:"glibc" pkg-ver:"2.44" pkg-src:"dl/glibc-2.44.tar.xz"`
	GCC          *gcc.GCCPkg           `pkg-name:"gcc" pkg-ver:"16.2.0" pkg-src:"dl/gcc-16.2.0.tar.xz"`

	Make      *makepkg.MakePkg        `pkg-name:"make" pkg-ver:"4.4.1" pkg-src:"dl/make-4.4.1.tar.lz"`
	Bash      *bash.BashPkg           `pkg-name:"bash" pkg-ver:"5.3" pkg-src:"dl/bash-5.3.tar.gz"`
	CoreUtils *coreutils.CoreutilsPkg `pkg-name:"coreutils" pkg-ver:"9.12" pkg-src:"dl/coreutils-9.12.tar.xz"`
	Sed       *sed.SedPkg             `pkg-name:"sed" pkg-ver:"4.10" pkg-src:"dl/sed-4.10.tar.xz"`
	Gawk      *gawk.GawkPkg           `pkg-name:"gawk" pkg-ver:"5.4.1" pkg-src:"dl/gawk-5.4.1.tar.xz"`
	Grep      *grep.GrepPkg           `pkg-name:"grep" pkg-ver:"3.12" pkg-src:"dl/grep-3.12.tar.xz"`
	M4        *m4.M4Pkg               `pkg-name:"m4" pkg-ver:"1.4.21" pkg-src:"dl/m4-1.4.21.tar.xz"`
	Bison     *bison.BisonPkg         `pkg-name:"bison" pkg-ver:"3.8" pkg-src:"dl/bison-3.8.tar.lz"`
	Tar       *tar.TarPkg             `pkg-name:"tar" pkg-ver:"1.35" pkg-src:"dl/tar-1.35.tar.xz"`
	GZip      *gzip.GzipPkg           `pkg-name:"gzip" pkg-ver:"1.15" pkg-src:"dl/gzip-1.15.tar.xz"`
	XZ        *xz.XZPkg               `pkg-name:"xz" pkg-ver:"5.8.4" pkg-src:"dl/xz-5.8.4.tar.xz"`
	LZip      *clzip.ClzipPkg         `pkg-name:"clzip" pkg-ver:"1.16" pkg-src:"dl/clzip-1.16.tar.gz"`
	FindUtils *findutils.FindutilsPkg `pkg-name:"findutils" pkg-ver:"4.11.0" pkg-src:"dl/findutils-4.11.0.tar.xz"`
	DiffUtils *diffutils.DiffutilsPkg `pkg-name:"diffutils" pkg-ver:"3.12" pkg-src:"dl/diffutils-3.12.tar.xz"`

	// Libraries used by Python's optional extension modules.
	LibFFI    *libffi.LibFFIPkg       `pkg-name:"libffi" pkg-ver:"3.8.2" pkg-src:"dl/libffi-3.8.2.tar.gz"`
	NCurses   *ncurses.NcursesPkg     `pkg-name:"ncurses" pkg-ver:"6.6" pkg-src:"dl/ncurses-6.6.tar.gz"`
	Readline  *readline.ReadlinePkg   `pkg-name:"readline" pkg-ver:"8.3" pkg-src:"dl/readline-8.3.tar.gz"`
	SQLite    *sqlite.SQLitePkg       `pkg-name:"sqlite" pkg-ver:"3.54.1" pkg-src:"dl/sqlite-autoconf-3540100.tar.gz"`
	BZip2     *bzip2.Bzip2Pkg         `pkg-name:"bzip2" pkg-ver:"1.0.8" pkg-src:"dl/bzip2-1.0.8.tar.gz"`
	Zstd      *zstd.ZstdPkg           `pkg-name:"zstd" pkg-ver:"1.6.0" pkg-src:"dl/zstd-1.6.0.tar.gz"`
	GDBM      *gdbm.GDBMPkg           `pkg-name:"gdbm" pkg-ver:"1.26" pkg-src:"dl/gdbm-1.26.tar.gz"`
	UtilLinux *utillinux.UtilLinuxPkg `pkg-name:"util-linux" pkg-ver:"2.42.4" pkg-src:"dl/util-linux-2.42.4.tar.xz"`
	Perl      *perl.PerlPkg           `pkg-name:"perl" pkg-ver:"5.44.0" pkg-src:"dl/perl-5.44.0.tar.gz"`
	OpenSSL   *openssl.OpenSSLPkg     `pkg-name:"openssl" pkg-ver:"4.1.0" pkg-src:"dl/openssl-4.1.0.tar.gz"`

	Python *python.PythonPkg `pkg-name:"python" pkg-ver:"3.15.2" pkg-src:"dl/Python-3.15.2.tar.xz"`
}

// newPackages constructs the package list for arch. Sources and dependency
// fields are filled by [Packages.Fill].
func newPackages(arch Arch) *Packages {
	p := &Packages{
		Rsync:        &rsync.RsyncPkg{},
		LinuxHeaders: &linux.HeaderPkg{Arch: arch.KernelArch},
		BinUtils:     &binutils.BinutilsPkg{},
		GMP:          &gmp.GMPPkg{},
		MPFR:         &mpfr.MPFRPkg{},
		MPC:          &mpc.MPCPkg{},
		ZLib:         &zlib.ZlibPkg{},
		GLibC:        &glibc.GLibCPkg{LibDir: arch.LibDir},
		GCC:          &gcc.GCCPkg{},
		Make:         &makepkg.MakePkg{},
		Bash:         &bash.BashPkg{},
		CoreUtils:    &coreutils.CoreutilsPkg{},
		Sed:          &sed.SedPkg{},
		Gawk:         &gawk.GawkPkg{},
		Grep:         &grep.GrepPkg{},
		M4:           &m4.M4Pkg{},
		Bison:        &bison.BisonPkg{},
		Tar:          &tar.TarPkg{},
		GZip:         &gzip.GzipPkg{},
		XZ:           &xz.XZPkg{},
		LZip:         &clzip.ClzipPkg{},
		FindUtils:    &findutils.FindutilsPkg{},
		DiffUtils:    &diffutils.DiffutilsPkg{},
		LibFFI:       &libffi.LibFFIPkg{},
		NCurses:      &ncurses.NcursesPkg{},
		Readline:     &readline.ReadlinePkg{},
		SQLite:       &sqlite.SQLitePkg{},
		BZip2:        &bzip2.Bzip2Pkg{},
		Zstd:         &zstd.ZstdPkg{},
		GDBM:         &gdbm.GDBMPkg{},
		UtilLinux:    &utillinux.UtilLinuxPkg{},
		Perl:         &perl.PerlPkg{},
		OpenSSL:      &openssl.OpenSSLPkg{},
		Python:       &python.PythonPkg{},
	}

	// Link the packages that are built in this run and have no usable
	// prebuilt counterpart yet.
	p.Readline.NCurses = p.NCurses
	p.GLibC.Python = p.Python
	p.Python.LibFFI = p.LibFFI
	p.Python.NCurses = p.NCurses
	p.Python.Readline = p.Readline
	p.Python.SQLite = p.SQLite
	p.Python.BZip2 = p.BZip2
	p.Python.Zstd = p.Zstd
	p.Python.GDBM = p.GDBM
	p.Python.UtilLinux = p.UtilLinux
	p.Python.OpenSSL = p.OpenSSL
	return p
}

// Fill gives every package a source tree built from its tags and resolves its
// dependency fields against the providers. Any provider accepted by
// [build.Fill] works, including a [github.com/Tnze/TnzeOS/build/bundle.Bundle].
func (p *Packages) Fill(providers ...any) error {
	// The list itself provides the packages it builds, such as rsync for the
	// kernel headers.
	providers = append(providers, p)
	if err := p.fillSources(providers...); err != nil {
		return err
	}
	return p.fillDependencies(providers...)
}

// fillDependencies resolves the `dep-name` fields of every package. Sources
// must already be set, either by [Packages.Fill] or by a caller that built an
// environment between source filling and dependency filling.
func (p *Packages) fillDependencies(providers ...any) error {
	for _, pkg := range p.all() {
		if err := build.Fill(pkg, providers...); err != nil {
			return fmt.Errorf("fill %s: %w", pkg.Descriptor().Name, err)
		}
	}
	return nil
}

// fillSources creates a [source.SourcePkg] from the `pkg-*` tags of every
// package field and assigns it to the package's Source field.
func (p *Packages) fillSources(providers ...any) error {
	v := reflect.ValueOf(p).Elem()
	for i := 0; i < v.NumField(); i++ {
		field := v.Type().Field(i)
		if !field.IsExported() {
			continue
		}
		value := v.Field(i)
		if value.Kind() == reflect.Pointer && value.IsNil() {
			continue
		}
		name := field.Tag.Get("pkg-name")
		version := field.Tag.Get("pkg-ver")
		path := field.Tag.Get("pkg-src")
		if name == "" || version == "" || path == "" {
			continue
		}

		pkg, ok := reflect.TypeAssert[build.Pkg](value)
		if !ok {
			return fmt.Errorf("%s: pkg-* tags on a non-package field", field.Name)
		}
		src := &source.SourcePkg{Name: name, Version: version, Path: path}
		if err := build.Fill(src, providers...); err != nil {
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
		if field.Kind() == reflect.Pointer && field.IsNil() {
			continue
		}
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
func (p *Packages) publications(prebuilts *common.HostPrebuiltPkgs, cross *gcc.CrossToolchain) []Publication {
	// A cross toolchain already builds the kernel headers and the target libc
	// while setting up the base, so publish those instead of building them a
	// second time from the package list.
	var headers, libc build.Pkg = p.LinuxHeaders, p.GLibC
	if cross != nil {
		headers, libc = cross.Headers, cross.LibC
	}
	return []Publication{
		{Built: headers, As: &prebuilts.LinuxHeaders},
		{Built: p.BinUtils, As: &prebuilts.BinUtils},
		{Built: p.GMP, As: &prebuilts.GMP},
		{Built: p.MPFR, As: &prebuilts.MPFR},
		{Built: p.MPC, As: &prebuilts.MPC},
		{Built: p.ZLib, As: &prebuilts.ZLib},
		{Built: libc, As: &prebuilts.GLibC},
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
	}
}
