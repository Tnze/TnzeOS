// Package bootstrap provide bundle defines for prebuilt packages
package bootstrap

import (
	"errors"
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
	"github.com/Tnze/TnzeOS/pkgs/cmake"
	"github.com/Tnze/TnzeOS/pkgs/gnu"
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
	gnumake "github.com/Tnze/TnzeOS/pkgs/gnu/make"
	"github.com/Tnze/TnzeOS/pkgs/gnu/mpc"
	"github.com/Tnze/TnzeOS/pkgs/gnu/mpfr"
	"github.com/Tnze/TnzeOS/pkgs/gnu/ncurses"
	"github.com/Tnze/TnzeOS/pkgs/gnu/sed"
	"github.com/Tnze/TnzeOS/pkgs/gnu/tar"
	"github.com/Tnze/TnzeOS/pkgs/linux"
	utillinux "github.com/Tnze/TnzeOS/pkgs/linux/util-linux"
	"github.com/Tnze/TnzeOS/pkgs/llvm"
	"github.com/Tnze/TnzeOS/pkgs/ninja"
	"github.com/Tnze/TnzeOS/pkgs/openssl"
	"github.com/Tnze/TnzeOS/pkgs/perl"
	"github.com/Tnze/TnzeOS/pkgs/prebuilt"
	"github.com/Tnze/TnzeOS/pkgs/python"
	"github.com/Tnze/TnzeOS/pkgs/readline"
	"github.com/Tnze/TnzeOS/pkgs/rsync"
	"github.com/Tnze/TnzeOS/pkgs/rust"
	"github.com/Tnze/TnzeOS/pkgs/sqlite"
	"github.com/Tnze/TnzeOS/pkgs/xz"
	"github.com/Tnze/TnzeOS/pkgs/zlib"
	"github.com/Tnze/TnzeOS/pkgs/zstd"
)

type Bundle struct {
	LinuxHeaders build.Pkg
	LibC         build.Pkg

	BinUtils  build.Pkg
	CoreUtils build.Pkg
	DiffUtils build.Pkg
	FindUtils build.Pkg
	UtilLinux build.Pkg

	GMP  build.Pkg
	MPFR build.Pkg
	MPC  build.Pkg

	Bash build.Pkg
	GAwk build.Pkg
	Grep build.Pkg
	Sed  build.Pkg

	Bison build.Pkg

	Tar   build.Pkg
	GZip  build.Pkg
	CLZip build.Pkg
	Zstd  build.Pkg
	XZ    build.Pkg

	GCC  build.Pkg
	Make build.Pkg
	M4   build.Pkg
	// Perl   build.Pkg // Perl could not be cross compiled
	Python build.Pkg

	// Rust components are split like rustup: the host rustc package carries
	// the compiler and host std, cargo is separate, and cross targets get a
	// rust-std-<target> package.
	Rustc   build.Pkg
	Cargo   build.Pkg
	RustStd build.Pkg

	// Libraries used by Python's optional extension modules.
	ZLib     build.Pkg
	LibFFI   build.Pkg
	NCurses  build.Pkg
	Readline build.Pkg
	SQLite   build.Pkg
	BZip2    build.Pkg
	GDBM     build.Pkg
	OpenSSL  build.Pkg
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

	var hostCC build.Toolchain
	if err := build.SelectToolchain(&hostCC, prebuilts, hostTriplet); err != nil {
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
	binutilsPkg.BuildCC = hostCC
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

	// findutils
	findutilsPkg, err := findutils.FromSource(hostPkgs, &bundle, sourceManager, triplets)
	if err != nil {
		return nil, fmt.Errorf("failed to create findutils pkg: %w", err)
	}
	bundle.FindUtils = findutilsPkg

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
	bashPkg.BuildCC = hostCC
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

	// gcc
	gccPkg, err := gcc.FromSource(hostPkgs, &bundle, &bundle, sourceManager, triplets)
	if err != nil {
		return nil, fmt.Errorf("failedto create gcc pkg: %w", err)
	}
	bundle.GCC = gccPkg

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
	hostPythonPkg, err := python.FromSource(prebuilts, prebuilts, sourceManager, crossToolsTriplets)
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

	// clzip
	clzipPkg, err := clzip.FromSource(hostPkgs, &bundle, sourceManager, triplets)
	if err != nil {
		return nil, fmt.Errorf("failed to create clzip pkg: %w", err)
	}
	bundle.CLZip = clzipPkg

	// Rust toolchain. The host compiler/cargo run on the build machine; the
	// target std package is built for target (which may differ from host).
	// LLVM must include the target backend, which comes from llvmTriplets.
	llvmTriplets := gnu.PlatformTriplets{
		Build:  hostTriplet,
		Host:   hostTriplet,
		Target: target,
	}
	llvmCMake, err := cmake.FromSource(prebuilts, prebuilts, sourceManager, llvmTriplets)
	if err != nil {
		return nil, fmt.Errorf("failed to create Rust LLVM cmake pkg: %w", err)
	}
	llvmNinja, err := ninja.FromSource(
		build.MultiProvider{build.SimpleProvider{llvmCMake}, prebuilts},
		prebuilts, sourceManager, llvmTriplets,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create Rust LLVM ninja pkg: %w", err)
	}
	llvmToolchain, err := llvm.FromSource(
		build.MultiProvider{build.SimpleProvider{llvmCMake, llvmNinja}, prebuilts},
		prebuilts, sourceManager, llvmTriplets,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create Rust LLVM pkg: %w", err)
	}

	// Prefer prebuilt host tools and the prebuilt native C toolchain when
	// filling Rust's host build/runtime dependencies; hostPkgs still supplies
	// the cross toolchain for StdPkg's target selection.
	rustHostPkgs := build.MultiProvider{
		prebuilts,
		build.SimpleProvider{hostPerlPkg},
		hostPkgs,
	}
	rustHostTriplets := gnu.PlatformTriplets{Build: hostTriplet, Host: hostTriplet, Target: hostTriplet}
	stage0 := rust.Stage0{Rustc: prebuilts.Rustc, Cargo: prebuilts.Cargo}
	rustcPkg, err := rust.RustcFromSource(rustHostPkgs, sourceManager, rustHostTriplets, stage0, llvmToolchain)
	if err != nil {
		return nil, fmt.Errorf("failed to create rustc pkg: %w", err)
	}
	bundle.Rustc = rustcPkg
	cargoPkg, err := rust.CargoFromSource(rustHostPkgs, sourceManager, rustHostTriplets, stage0)
	if err != nil {
		return nil, fmt.Errorf("failed to create cargo pkg: %w", err)
	}
	bundle.Cargo = cargoPkg

	if target != hostTriplet {
		rustStdTriplets := gnu.PlatformTriplets{Build: hostTriplet, Host: hostTriplet, Target: target}
		stdPkg, err := rust.StdFromSource(rustHostPkgs, &bundle, sourceManager, rustStdTriplets, rustcPkg, cargoPkg)
		if err != nil {
			return nil, fmt.Errorf("failed to create rust-std pkg: %w", err)
		}
		bundle.RustStd = stdPkg
	}

	return &bundle, nil
}

func FromPrebuilts(prebuiltsDir string) (*Bundle, error) {
	// Read all prebuilt packages
	entries, err := os.ReadDir(prebuiltsDir)
	if err != nil {
		return nil, fmt.Errorf("cannot read prebuilts dir: %w", err)
	}

	type pkg struct {
		name    string
		version string
	}
	prebuilts := make([]pkg, 0, len(entries))

	// directory names in prebuilts follow this format:
	// <name>-<version>[-<sha3-256>]
	// The hash suffix is optional: prebuilt packages are identified by name and
	// version only, so the hash carries no meaning and may be absent.
	r := regexp.MustCompile(`^(?P<name>[A-Za-z0-9_-]+)-(?P<version>\d+(?:\.\d+)*)(?:-[0-9A-Za-z]{64})?$`)
	nameId := r.SubexpIndex("name")
	versionId := r.SubexpIndex("version")
	for _, entry := range entries {
		entryName := entry.Name()
		submatches := r.FindStringSubmatch(entryName)
		if submatches == nil {
			continue
		}

		prebuilts = append(prebuilts, pkg{
			name:    submatches[nameId],
			version: submatches[versionId],
		})
	}

	// Fill bundle with prebuilt packages.
	var bundle Bundle
	findPrebuilt := func(pattern string) (*prebuilt.PrebuiltPkg, error) {
		r, err := regexp.Compile(`\A(?:` + pattern + `)\z`)
		if err != nil {
			return nil, fmt.Errorf("invalid package pattern %q: %w", pattern, err)
		}
		for _, p := range prebuilts {
			if r.MatchString(p.name) {
				slog.Debug("Found package for prebuilt bundle", "name", p.name, "version", p.version)
				return &prebuilt.PrebuiltPkg{PkgName: p.name, PkgVersion: p.version}, nil
			}
		}
		return nil, fmt.Errorf("package %s not found", pattern)
	}
	assign := func(dst *build.Pkg, pattern string) error {
		p, err := findPrebuilt(pattern)
		if err != nil {
			return err
		}
		*dst = p
		return nil
	}
	if err := errors.Join(
		assign(&bundle.LinuxHeaders, "linux-headers"),
		assign(&bundle.LibC, "glibc|musl"),
		assign(&bundle.BinUtils, "binutils"),
		assign(&bundle.CoreUtils, "coreutils"),
		assign(&bundle.DiffUtils, "diffutils"),
		assign(&bundle.FindUtils, "findutils"),
		assign(&bundle.UtilLinux, "util-linux"),
		assign(&bundle.GMP, "gmp"),
		assign(&bundle.MPFR, "mpfr"),
		assign(&bundle.MPC, "mpc"),
		assign(&bundle.Bash, "bash"),
		assign(&bundle.GAwk, "gawk"),
		assign(&bundle.Grep, "grep"),
		assign(&bundle.Sed, "sed"),
		assign(&bundle.Bison, "bison"),
		assign(&bundle.Tar, "tar"),
		assign(&bundle.GZip, "gzip"),
		assign(&bundle.CLZip, "clzip|lzip"),
		assign(&bundle.Zstd, "zstd"),
		assign(&bundle.XZ, "xz"),
		assign(&bundle.GCC, "gcc"),
		assign(&bundle.Make, "make"),
		assign(&bundle.M4, "m4"),
		assign(&bundle.Python, "python"),
		assign(&bundle.Rustc, "rustc|rust"),
		assign(&bundle.Cargo, "cargo|rust"),
		assign(&bundle.ZLib, "zlib"),
		assign(&bundle.LibFFI, "libffi"),
		assign(&bundle.NCurses, "ncurses"),
		assign(&bundle.Readline, "readline"),
		assign(&bundle.SQLite, "sqlite"),
		assign(&bundle.BZip2, "bzip2"),
		assign(&bundle.GDBM, "gdbm"),
		assign(&bundle.OpenSSL, "openssl"),
	); err != nil {
		return nil, err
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

	for _, pkg := range []build.Pkg{bundle.Rustc, bundle.Cargo} {
		if p, ok := pkg.(*prebuilt.PrebuiltPkg); ok {
			p.RuntimeDeps = []build.Pkg{
				bundle.LibC, bundle.GCC, bundle.ZLib, bundle.Zstd,
			}
		}
	}

	return &bundle, nil
}
