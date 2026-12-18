// Package bootstrap provide bundle defines for prebuilt packages
package bootstrap

import (
	"fmt"
	"iter"
	"log/slog"
	"os"
	"reflect"
	"regexp"
	"runtime"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/build/source"
	"github.com/Tnze/TnzeOS/pkgs/bzip2"
	"github.com/Tnze/TnzeOS/pkgs/clzip"
	"github.com/Tnze/TnzeOS/pkgs/gnu"
	"github.com/Tnze/TnzeOS/pkgs/gnu/bash"
	"github.com/Tnze/TnzeOS/pkgs/gnu/binutils"
	"github.com/Tnze/TnzeOS/pkgs/gnu/bison"
	"github.com/Tnze/TnzeOS/pkgs/gnu/coreutils"
	"github.com/Tnze/TnzeOS/pkgs/gnu/diffutils"
	"github.com/Tnze/TnzeOS/pkgs/gnu/gawk"
	"github.com/Tnze/TnzeOS/pkgs/gnu/gdbm"
	"github.com/Tnze/TnzeOS/pkgs/gnu/glibc"
	"github.com/Tnze/TnzeOS/pkgs/gnu/gmp"
	"github.com/Tnze/TnzeOS/pkgs/gnu/grep"
	"github.com/Tnze/TnzeOS/pkgs/gnu/gzip"
	"github.com/Tnze/TnzeOS/pkgs/gnu/libffi"
	"github.com/Tnze/TnzeOS/pkgs/gnu/m4"
	gnumake "github.com/Tnze/TnzeOS/pkgs/gnu/make"
	"github.com/Tnze/TnzeOS/pkgs/gnu/mpc"
	"github.com/Tnze/TnzeOS/pkgs/gnu/mpfr"
	"github.com/Tnze/TnzeOS/pkgs/gnu/ncurses"
	"github.com/Tnze/TnzeOS/pkgs/gnu/sed"
	"github.com/Tnze/TnzeOS/pkgs/gnu/tar"
	utillinux "github.com/Tnze/TnzeOS/pkgs/gnu/util-linux"
	"github.com/Tnze/TnzeOS/pkgs/linux"
	"github.com/Tnze/TnzeOS/pkgs/openssl"
	"github.com/Tnze/TnzeOS/pkgs/perl"
	"github.com/Tnze/TnzeOS/pkgs/prebuilt"
	"github.com/Tnze/TnzeOS/pkgs/python"
	"github.com/Tnze/TnzeOS/pkgs/readline"
	"github.com/Tnze/TnzeOS/pkgs/rsync"
	"github.com/Tnze/TnzeOS/pkgs/sqlite"
	"github.com/Tnze/TnzeOS/pkgs/xz"
	"github.com/Tnze/TnzeOS/pkgs/zlib"
	"github.com/Tnze/TnzeOS/pkgs/zstd"
)

type Bundle struct {
	LinuxHeaders build.Pkg `dep-type:"sysroot" dep-name:"linux-headers"`
	LibC         build.Pkg `dep-type:"build" dep-name:"glibc|musl"`

	BinUtils  build.Pkg `dep-type:"build" dep-name:"binutils"`
	CoreUtils build.Pkg `dep-type:"build" dep-name:"coreutils"`
	DiffUtils build.Pkg `dep-type:"build" dep-name:"diffutils"`
	FindUtils build.Pkg `dep-type:"build" dep-name:"findutils"`
	UtilLinux build.Pkg `dep-type:"build" dep-name:"util-linux"`

	GMP  build.Pkg `dep-type:"build" dep-name:"gmp"`
	MPFR build.Pkg `dep-type:"build" dep-name:"mpfr"`
	MPC  build.Pkg `dep-type:"build" dep-name:"mpc"`

	Bash build.Pkg `dep-type:"build" dep-name:"bash"`
	GAwk build.Pkg `dep-type:"build" dep-name:"gawk"`
	Grep build.Pkg `dep-type:"build" dep-name:"grep"`
	Sed  build.Pkg `dep-type:"build" dep-name:"sed"`

	Bison build.Pkg `dep-type:"build" dep-name:"bison"`

	Tar   build.Pkg `dep-type:"build" dep-name:"tar"`
	GZip  build.Pkg `dep-type:"build" dep-name:"gzip"`
	CLZip build.Pkg `dep-type:"build" dep-name:"clzip|lzip"`
	Zstd  build.Pkg `dep-type:"build" dep-name:"zstd"`
	XZ    build.Pkg `dep-type:"build" dep-name:"xz"`

	GCC  build.Pkg `dep-type:"build" dep-name:"gcc"`
	Make build.Pkg `dep-type:"build" dep-name:"make"`
	M4   build.Pkg `dep-type:"build" dep-name:"m4"`
	// Perl   build.Pkg `dep-type:"build" dep-name:"perl"` // Perl could not be cross compiled
	Python build.Pkg `dep-type:"build" dep-name:"python"`

	// Libraries used by Python's optional extension modules.
	ZLib     build.Pkg `dep-type:"build" dep-name:"zlib"`
	LibFFI   build.Pkg `dep-type:"build" dep-name:"libffi"`
	NCurses  build.Pkg `dep-type:"build" dep-name:"ncurses"`
	Readline build.Pkg `dep-type:"build" dep-name:"readline"`
	SQLite   build.Pkg `dep-type:"build" dep-name:"sqlite"`
	BZip2    build.Pkg `dep-type:"build" dep-name:"bzip2"`
	GDBM     build.Pkg `dep-type:"build" dep-name:"gdbm"`
	OpenSSL  build.Pkg `dep-type:"build" dep-name:"openssl"`
}

// AllPkgs implements [build.PkgProvider].
func (b *Bundle) AllPkgs() iter.Seq[build.Pkg] {
	return func(yield func(build.Pkg) bool) {
		for _, pkg := range reflect.ValueOf(b).Elem().Fields() {
			pkg, ok := reflect.TypeAssert[build.Pkg](pkg)
			if !ok || pkg == nil {
				continue
			}
			if !yield(pkg) {
				break
			}
		}
	}
}

var _ build.PkgProvider = (*Bundle)(nil)

type BundleOptions struct {
	Arch string // amd64, aarch64
}

func FromSource(prebuilts *Bundle, sourceManager *source.SourceManager, options *BundleOptions) (*Bundle, error) {
	hostTriplet := gnu.TargetTriplet(runtime.GOARCH)
	// rsync is a host tool used to build linux-headers, so it is compiled
	// for the build machine.
	rsyncPkg, err := rsync.FromSource(prebuilts, prebuilts, sourceManager,
		gnu.PlatformTriplets{Build: hostTriplet, Host: hostTriplet})
	if err != nil {
		return nil, fmt.Errorf("failed to create rsync pkg: %w", err)
	}

	hostCC, err := build.SelectToolchain(prebuilts, hostTriplet)
	if err != nil {
		return nil, fmt.Errorf("failed to select host toolchain: %w", err)
	}

	var bundle Bundle

	// linux-headers
	linuxHeadersPkg, err := linux.FromSource(
		build.MultiProvider{prebuilts, build.SimpleProvider{rsyncPkg}},
		sourceManager,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create linux-header pkg: %w", err)
	}
	linuxHeadersPkg.Arch = options.Arch
	bundle.LinuxHeaders = linuxHeadersPkg

	host := hostTriplet
	target := gnu.TargetTriplet(options.Arch)
	crossToolsTriplets := gnu.PlatformTriplets{Build: host, Host: host, Target: target}
	triplets := gnu.PlatformTriplets{Build: host, Host: target, Target: target}

	// cross binutils
	hostCrossBinUtilsPkg, err := binutils.FromSource(prebuilts, prebuilts, sourceManager, crossToolsTriplets)
	if err != nil {
		return nil, fmt.Errorf("failed to create cross binutils: %w", err)
	}
	if hostCrossBinUtilsPkg.Target() != hostCrossBinUtilsPkg.PlatformTriplets.Host {
		// Only a cross toolchain installs its tools with the target triplet
		// prefix; when host == target the tools are installed unprefixed.
		hostCrossBinUtilsPkg.ProgramPrefix = hostCrossBinUtilsPkg.Target() + "-"
	}

	// cross gcc
	hostCrossGCCPkg, err := crossGCC(prebuilts, hostCrossBinUtilsPkg, linuxHeadersPkg, sourceManager, crossToolsTriplets, triplets)
	if err != nil {
		return nil, fmt.Errorf("failed to create cross gcc pkg: %w", err)
	}

	// host perl
	hostPerlPkg, err := perl.FromSource(
		build.MultiProvider{
			build.SimpleProvider{hostCC},
			prebuilts,
		},
		prebuilts, sourceManager, crossToolsTriplets)
	if err != nil {
		return nil, fmt.Errorf("failed to create perl pkg: %w", err)
	}

	// Host packages
	hostPkgs := build.MultiProvider{
		build.SimpleProvider{hostCrossGCCPkg, hostCrossBinUtilsPkg},
		prebuilts,
	}

	// glibc
	glibcPkg, err := glibc.FromSource(hostPkgs, &bundle, sourceManager, triplets)
	if err != nil {
		return nil, fmt.Errorf("failed to create glibc pkg: %w", err)
	}
	bundle.LibC = glibcPkg

	// binutils
	binutilsPkg, err := binutils.FromSource(hostPkgs, &bundle, sourceManager, triplets)
	if err != nil {
		return nil, fmt.Errorf("failed to create binutils pkg: %w", err)
	}
	binutilsPkg.HostCC = hostCC
	if binutilsPkg.Target() != binutilsPkg.PlatformTriplets.Host {
		// The tools of a cross toolchain are installed with the target
		// triplet prefix; a native toolchain installs them unprefixed.
		binutilsPkg.ProgramPrefix = binutilsPkg.Target() + "-"
	}
	bundle.BinUtils = binutilsPkg

	// coreutils
	coreutilsPkg, err := coreutils.FromSource(hostPkgs, &bundle, sourceManager, triplets)
	if err != nil {
		return nil, fmt.Errorf("failed to create coreutils pkg: %w", err)
	}
	bundle.CoreUtils = coreutilsPkg

	// diffutils
	diffutilsPkg, err := diffutils.FromSource(hostPkgs, &bundle, sourceManager, triplets)
	if err != nil {
		return nil, fmt.Errorf("failed to create diffutils pkg: %w", err)
	}
	bundle.DiffUtils = diffutilsPkg

	// util-linux
	utilLinuxPkg, err := utillinux.FromSource(hostPkgs, &bundle, sourceManager, triplets)
	if err != nil {
		return nil, fmt.Errorf("failed to create util-linux pkg: %w", err)
	}
	bundle.UtilLinux = utilLinuxPkg

	// bash
	bashPkg, err := bash.FromSource(hostPkgs, &bundle, sourceManager, triplets)
	if err != nil {
		return nil, fmt.Errorf("failed to create bash pkg: %w", err)
	}
	bashPkg.HostCC = hostCC
	bundle.Bash = bashPkg

	// gawk
	gawkPkg, err := gawk.FromSource(hostPkgs, &bundle, sourceManager, triplets)
	if err != nil {
		return nil, fmt.Errorf("failed to create gawk pkg: %w", err)
	}
	bundle.GAwk = gawkPkg

	// gmp
	gmpPkg, err := gmp.FromSource(hostPkgs, &bundle, sourceManager, triplets)
	if err != nil {
		return nil, fmt.Errorf("failed to create gmp pkg: %w", err)
	}
	gmpPkg.HostCC = hostCC
	bundle.GMP = gmpPkg

	// mpfr
	mpfrPkg, err := mpfr.FromSource(hostPkgs, &bundle, sourceManager, triplets)
	if err != nil {
		return nil, fmt.Errorf("failed to create mpfr pkg: %w", err)
	}
	bundle.MPFR = mpfrPkg

	// mpc
	mpcPkg, err := mpc.FromSource(hostPkgs, &bundle, sourceManager, triplets)
	if err != nil {
		return nil, fmt.Errorf("failed to create mpc pkg: %w", err)
	}
	bundle.MPC = mpcPkg

	// grep
	grepPkg, err := grep.FromSource(hostPkgs, &bundle, sourceManager, triplets)
	if err != nil {
		return nil, fmt.Errorf("failed to create grep pkg: %w", err)
	}
	bundle.Grep = grepPkg

	// sed
	sedPkg, err := sed.FromSource(hostPkgs, &bundle, sourceManager, triplets)
	if err != nil {
		return nil, fmt.Errorf("failed to create sed pkg: %w", err)
	}
	bundle.Sed = sedPkg

	// bison
	bisonPkg, err := bison.FromSource(hostPkgs, &bundle, sourceManager, triplets)
	if err != nil {
		return nil, fmt.Errorf("failed to create bison pkg: %w", err)
	}
	bundle.Bison = bisonPkg

	// tar
	tarPkg, err := tar.FromSource(hostPkgs, &bundle, sourceManager, triplets)
	if err != nil {
		return nil, fmt.Errorf("failed to create tar pkg: %w", err)
	}
	bundle.Tar = tarPkg

	// gzip
	gzipPkg, err := gzip.FromSource(hostPkgs, &bundle, sourceManager, triplets)
	if err != nil {
		return nil, fmt.Errorf("failed to create gzip pkg: %w", err)
	}
	gzipPkg.HostCC = hostCC
	bundle.GZip = gzipPkg

	// xz
	xzPkg, err := xz.FromSource(hostPkgs, &bundle, sourceManager, triplets)
	if err != nil {
		return nil, fmt.Errorf("failed to create xz pkg: %w", err)
	}
	bundle.XZ = xzPkg

	// make
	makePkg, err := gnumake.FromSource(hostPkgs, &bundle, sourceManager, triplets)
	if err != nil {
		return nil, fmt.Errorf("failed to create make pkg: %w", err)
	}
	bundle.Make = makePkg

	// m4
	m4Pkg, err := m4.FromSource(hostPkgs, &bundle, sourceManager, triplets)
	if err != nil {
		return nil, fmt.Errorf("failed to create m4 pkg: %w", err)
	}
	bundle.M4 = m4Pkg

	// zstd
	zstdPkg, err := zstd.FromSource(hostPkgs, &bundle, sourceManager, triplets)
	if err != nil {
		return nil, fmt.Errorf("failed to create zstd pkg: %w", err)
	}
	bundle.Zstd = zstdPkg

	// zlib
	zlibPkg, err := zlib.FromSource(hostPkgs, &bundle, sourceManager, triplets)
	if err != nil {
		return nil, fmt.Errorf("failed to create zlib pkg: %w", err)
	}
	bundle.ZLib = zlibPkg

	// libffi
	libffiPkg, err := libffi.FromSource(hostPkgs, &bundle, sourceManager, triplets)
	if err != nil {
		return nil, fmt.Errorf("failed to create libffi pkg: %w", err)
	}
	bundle.LibFFI = libffiPkg

	// ncurses
	ncursesPkg, err := ncurses.FromSource(hostPkgs, &bundle, sourceManager, triplets)
	if err != nil {
		return nil, fmt.Errorf("failed to create ncurses pkg: %w", err)
	}
	ncursesPkg.HostCC = hostCC
	bundle.NCurses = ncursesPkg

	// readline
	readlinePkg, err := readline.FromSource(hostPkgs, &bundle, sourceManager, triplets)
	if err != nil {
		return nil, fmt.Errorf("failed to create readline pkg: %w", err)
	}
	bundle.Readline = readlinePkg

	// sqlite
	sqlitePkg, err := sqlite.FromSource(hostPkgs, &bundle, sourceManager, triplets)
	if err != nil {
		return nil, fmt.Errorf("failed to create sqlite pkg: %w", err)
	}
	sqlitePkg.HostCC = hostCC
	bundle.SQLite = sqlitePkg

	// bzip2
	bzip2Pkg, err := bzip2.FromSource(hostPkgs, &bundle, sourceManager, triplets)
	if err != nil {
		return nil, fmt.Errorf("failed to create bzip2 pkg: %w", err)
	}
	bundle.BZip2 = bzip2Pkg

	// gdbm
	gdbmPkg, err := gdbm.FromSource(hostPkgs, &bundle, sourceManager, triplets)
	if err != nil {
		return nil, fmt.Errorf("failed to create gdbm pkg: %w", err)
	}
	bundle.GDBM = gdbmPkg

	// openssl
	opensslPkg, err := openssl.FromSource(
		build.MultiProvider{
			hostPkgs,
			build.SimpleProvider{hostPerlPkg},
		},
		&bundle,
		sourceManager,
		options.Arch,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create openssl pkg: %w", err)
	}
	bundle.OpenSSL = opensslPkg

	// host python
	hostPythonPkg, err := python.FromSource(prebuilts, &bundle, sourceManager, crossToolsTriplets)
	if err != nil {
		return nil, fmt.Errorf("failed to create host python pkg: %w", err)
	}

	// python
	pythonPkg, err := python.FromSource(
		build.MultiProvider{
			build.SimpleProvider{hostPythonPkg},
			hostPkgs,
		},
		&bundle,
		sourceManager,
		triplets,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create python pkg: %w", err)
	}
	pythonPkg.HostCC = hostCC
	bundle.Python = pythonPkg

	// gcc
	// gccPkg, err := gcc.FromSource(hostPkgs, &bundle, &bundle, sourceManager, triplets)
	// if err != nil {
	// 	return nil, fmt.Errorf("failed to create gcc pkg: %w", err)
	// }
	// bundle.GCC = gccPkg

	// findutils
	// findutilsPkg, err := findutils.FromSource(hostPkgs, &bundle, sourceManager, triplets)
	// if err != nil {
	// 	return nil, fmt.Errorf("failed to create findutils pkg: %w", err)
	// }
	// bundle.FindUtils = findutilsPkg

	// clzip
	clzipPkg, err := clzip.FromSource(hostPkgs, &bundle, sourceManager, triplets)
	if err != nil {
		return nil, fmt.Errorf("failed to create clzip pkg: %w", err)
	}
	bundle.CLZip = clzipPkg

	return &bundle, nil
}

func FromPrebuilts(prebuiltsDir string) (*Bundle, error) {
	// Read all prebuit packages
	entries, err := os.ReadDir(prebuiltsDir)
	if err != nil {
		return nil, fmt.Errorf("cannot read prebuilts dir: %w", err)
	}

	type pkg struct {
		name    string
		version string
		hash    string
	}
	prebuilts := make([]pkg, 0, len(entries))

	// directory names in prebuilts follow this format:
	// <name>-<version>-<sha3-256>
	r := regexp.MustCompile(`^(?P<name>[A-Za-z0-9_-]+)-(?P<version>\d+(?:\.\d+)*)-(?P<hash>[0-9A-Za-z]{64})$`)
	nameId := r.SubexpIndex("name")
	versionId := r.SubexpIndex("version")
	hashId := r.SubexpIndex("hash")
	for _, entry := range entries {
		entryName := entry.Name()
		submatches := r.FindStringSubmatch(entryName)
		if submatches == nil {
			continue
		}

		prebuilts = append(prebuilts, pkg{
			name:    submatches[nameId],
			version: submatches[versionId],
			hash:    submatches[hashId],
		})
	}

	// Fill bundle with prebuilt package
	var bundle Bundle
	v := reflect.ValueOf(&bundle).Elem()
FillPkgs:
	for field, pkg := range v.Fields() {
		if !reflect.TypeFor[*prebuilt.PrebuiltPkg]().AssignableTo(field.Type) {
			continue
		}
		name, ok := field.Tag.Lookup("dep-name")
		if !ok {
			continue
		}

		r, err := regexp.Compile(`\A(?:` + name + `)\z`)
		if err != nil {
			return nil, fmt.Errorf("invalid dep-name cannot run as regexp: %w", err)
		}

		for _, v := range prebuilts {
			if r.MatchString(v.name) {
				slog.Debug("Found package for prebuilt bundle", "name", v.name, "version", v.version)
				pkg.Set(reflect.ValueOf(&prebuilt.PrebuiltPkg{
					Name:    v.name,
					Version: v.version,
					Hash:    v.hash,
				}))
				continue FillPkgs
			}
		}
		return nil, fmt.Errorf("package %s not found", name)
	}

	// Fix dependency relations
	bundle.LibC.(*prebuilt.PrebuiltPkg).RuntimeDeps = []build.Pkg{bundle.LinuxHeaders}
	bundle.BinUtils.(*prebuilt.PrebuiltPkg).RuntimeDeps = []build.Pkg{bundle.LibC}
	bundle.CoreUtils.(*prebuilt.PrebuiltPkg).RuntimeDeps = []build.Pkg{bundle.LibC}
	bundle.DiffUtils.(*prebuilt.PrebuiltPkg).RuntimeDeps = []build.Pkg{bundle.LibC}
	bundle.FindUtils.(*prebuilt.PrebuiltPkg).RuntimeDeps = []build.Pkg{bundle.LibC}
	bundle.UtilLinux.(*prebuilt.PrebuiltPkg).RuntimeDeps = []build.Pkg{bundle.LibC}

	bundle.GMP.(*prebuilt.PrebuiltPkg).RuntimeDeps = []build.Pkg{bundle.LibC}
	bundle.MPFR.(*prebuilt.PrebuiltPkg).RuntimeDeps = []build.Pkg{bundle.LibC, bundle.GMP}
	bundle.MPC.(*prebuilt.PrebuiltPkg).RuntimeDeps = []build.Pkg{bundle.LibC, bundle.GMP, bundle.MPFR}

	bundle.Bash.(*prebuilt.PrebuiltPkg).RuntimeDeps = []build.Pkg{bundle.LibC}
	bundle.GAwk.(*prebuilt.PrebuiltPkg).RuntimeDeps = []build.Pkg{bundle.LibC, bundle.MPFR, bundle.GMP}
	bundle.Grep.(*prebuilt.PrebuiltPkg).RuntimeDeps = []build.Pkg{bundle.LibC}
	bundle.Sed.(*prebuilt.PrebuiltPkg).RuntimeDeps = []build.Pkg{bundle.LibC}
	bundle.Bison.(*prebuilt.PrebuiltPkg).RuntimeDeps = []build.Pkg{bundle.LibC}

	bundle.Tar.(*prebuilt.PrebuiltPkg).RuntimeDeps = []build.Pkg{bundle.LibC}
	bundle.GZip.(*prebuilt.PrebuiltPkg).RuntimeDeps = []build.Pkg{bundle.LibC}
	bundle.CLZip.(*prebuilt.PrebuiltPkg).RuntimeDeps = []build.Pkg{bundle.LibC}
	bundle.Zstd.(*prebuilt.PrebuiltPkg).RuntimeDeps = []build.Pkg{bundle.LibC}
	bundle.XZ.(*prebuilt.PrebuiltPkg).RuntimeDeps = []build.Pkg{bundle.LibC}

	bundle.GCC.(*prebuilt.PrebuiltPkg).RuntimeDeps = []build.Pkg{
		bundle.LibC, bundle.LinuxHeaders,
		bundle.MPFR, bundle.GMP, bundle.MPC,
		bundle.BinUtils,
	}
	// Wrap the prebuilt GCC as a toolchain bundle now that its dependency
	// relations are fixed and the *prebuilt.PrebuiltPkg assertions are done.
	bundle.GCC = NewNativeToolchain(bundle.GCC, gnu.TargetTriplet(runtime.GOARCH))
	bundle.Make.(*prebuilt.PrebuiltPkg).RuntimeDeps = []build.Pkg{bundle.LibC}
	bundle.M4.(*prebuilt.PrebuiltPkg).RuntimeDeps = []build.Pkg{bundle.LibC}
	// bundle.Perl.(*prebuilt.PrebuiltPkg).RuntimeDeps = []build.Pkg{bundle.LibC}

	bundle.ZLib.(*prebuilt.PrebuiltPkg).RuntimeDeps = []build.Pkg{bundle.LibC}
	bundle.LibFFI.(*prebuilt.PrebuiltPkg).RuntimeDeps = []build.Pkg{bundle.LibC}
	bundle.NCurses.(*prebuilt.PrebuiltPkg).RuntimeDeps = []build.Pkg{bundle.LibC}
	bundle.Readline.(*prebuilt.PrebuiltPkg).RuntimeDeps = []build.Pkg{bundle.LibC, bundle.NCurses}
	bundle.SQLite.(*prebuilt.PrebuiltPkg).RuntimeDeps = []build.Pkg{bundle.LibC}
	bundle.BZip2.(*prebuilt.PrebuiltPkg).RuntimeDeps = []build.Pkg{bundle.LibC}
	bundle.GDBM.(*prebuilt.PrebuiltPkg).RuntimeDeps = []build.Pkg{bundle.LibC}
	bundle.OpenSSL.(*prebuilt.PrebuiltPkg).RuntimeDeps = []build.Pkg{bundle.LibC}

	bundle.Python.(*prebuilt.PrebuiltPkg).RuntimeDeps = []build.Pkg{
		bundle.LibC, bundle.ZLib, bundle.XZ,
		bundle.LibFFI, bundle.NCurses, bundle.Readline, bundle.SQLite,
		bundle.BZip2, bundle.Zstd, bundle.GDBM, bundle.UtilLinux, bundle.OpenSSL,
	}

	return &bundle, nil
}
