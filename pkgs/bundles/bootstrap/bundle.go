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
	"github.com/Tnze/TnzeOS/pkgs/build/bzip2"
	"github.com/Tnze/TnzeOS/pkgs/build/gnu"
	"github.com/Tnze/TnzeOS/pkgs/build/gnu/bash"
	"github.com/Tnze/TnzeOS/pkgs/build/gnu/binutils"
	"github.com/Tnze/TnzeOS/pkgs/build/gnu/bison"
	"github.com/Tnze/TnzeOS/pkgs/build/gnu/coreutils"
	"github.com/Tnze/TnzeOS/pkgs/build/gnu/diffutils"
	"github.com/Tnze/TnzeOS/pkgs/build/gnu/findutils"
	"github.com/Tnze/TnzeOS/pkgs/build/gnu/gawk"
	"github.com/Tnze/TnzeOS/pkgs/build/gnu/gcc"
	"github.com/Tnze/TnzeOS/pkgs/build/gnu/glibc"
	"github.com/Tnze/TnzeOS/pkgs/build/gnu/gmp"
	"github.com/Tnze/TnzeOS/pkgs/build/gnu/grep"
	"github.com/Tnze/TnzeOS/pkgs/build/gnu/gzip"
	"github.com/Tnze/TnzeOS/pkgs/build/gnu/m4"
	gnumake "github.com/Tnze/TnzeOS/pkgs/build/gnu/make"
	"github.com/Tnze/TnzeOS/pkgs/build/gnu/mpc"
	"github.com/Tnze/TnzeOS/pkgs/build/gnu/mpfr"
	"github.com/Tnze/TnzeOS/pkgs/build/gnu/sed"
	"github.com/Tnze/TnzeOS/pkgs/build/gnu/tar"
	"github.com/Tnze/TnzeOS/pkgs/build/linux"
	utillinux "github.com/Tnze/TnzeOS/pkgs/build/linux/util-linux"
	"github.com/Tnze/TnzeOS/pkgs/build/python"
	"github.com/Tnze/TnzeOS/pkgs/build/rsync"
	"github.com/Tnze/TnzeOS/pkgs/build/xz"
	"github.com/Tnze/TnzeOS/pkgs/prebuilt"
)

// Bundle is the minimal package set needed to rebuild the bootstrap
// toolchain. Packages outside the bootstrap dependency cycle (for example
// Python and its optional extension libraries) are built on top of it.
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
	XZ    build.Pkg
	BZip2 build.Pkg

	GCC       build.Pkg
	LibGCC    build.Pkg
	LibStdCXX build.Pkg
	Make      build.Pkg
	M4        build.Pkg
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

	host := hostTriplet
	target := gnu.TargetTriplet(options.Arch)
	crossToolsTriplets := gnu.PlatformTriplets{Build: host, Host: host, Target: target}
	triplets := gnu.PlatformTriplets{Build: host, Host: target, Target: target}

	// Host Python is required by glibc's build scripts. It runs on the build
	// machine and is built from source with the prebuilt bootstrap toolchain;
	// it is an intermediate tool, not a member of the bundle.
	hostPythonPkg, err := python.FromSource(prebuilts, prebuilts, sourceManager, crossToolsTriplets)
	if err != nil {
		return nil, fmt.Errorf("failed to create host python pkg: %w", err)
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

	// cross binutils
	hostCrossBinUtilsPkg, err := binutils.FromSource(prebuilts, prebuilts, sourceManager, crossToolsTriplets)
	if err != nil {
		return nil, fmt.Errorf("failed to create cross binutils: %w", err)
	}

	// cross gcc
	hostTools := build.MultiProvider{
		build.SimpleProvider{hostPythonPkg},
		prebuilts,
	}
	hostCrossGCCPkg, err := gcc.CrossFromSource(
		prebuilts,
		hostTools,
		hostCrossBinUtilsPkg,
		linuxHeadersPkg,
		sourceManager,
		crossToolsTriplets,
		triplets,
		nil,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create cross gcc pkg: %w", err)
	}

	// Host packages
	hostPkgs := build.MultiProvider{
		build.SimpleProvider{hostCrossGCCPkg, hostCrossBinUtilsPkg, hostPythonPkg},
		prebuilts,
	}

	// glibc
	glibcPkg, err := glibc.FromSource(hostPkgs, &bundle, sourceManager, triplets)
	if err != nil {
		return nil, fmt.Errorf("failed to create glibc pkg: %w", err)
	}
	bundle.LibC = glibcPkg
	// The cross compiler was configured against glibc-initial so it could
	// build the real libc. From now on, programs compiled with it depend on
	// the final libc instead of the bootstrap one.
	hostCrossGCCPkg.SetTargetLibC(glibcPkg)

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
	bundle.LibGCC = gccPkg.TargetLibGCC()
	bundle.LibStdCXX = gccPkg.TargetLibStdCXX()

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

	// bzip2
	bzip2Pkg, err := bzip2.FromSource(hostPkgs, &bundle, sourceManager, triplets)
	if err != nil {
		return nil, fmt.Errorf("failed to create bzip2 pkg: %w", err)
	}
	bundle.BZip2 = bzip2Pkg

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
	assignOptional := func(dst *build.Pkg, pattern string) {
		if p, err := findPrebuilt(pattern); err == nil {
			*dst = p
		}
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
		assign(&bundle.XZ, "xz"),
		assign(&bundle.BZip2, "bzip2"),
		assign(&bundle.GCC, "gcc"),
		assign(&bundle.Make, "make"),
		assign(&bundle.M4, "m4"),
	); err != nil {
		return nil, err
	}

	// Older prebuilt bundles predate the split target runtime packages, so
	// libgcc and libstdcxx are optional when loading prebuilts.
	assignOptional(&bundle.LibGCC, "libgcc")
	assignOptional(&bundle.LibStdCXX, "libstdcxx")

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
	bundle.XZ.(*prebuilt.PrebuiltPkg).RuntimeDeps = []build.Pkg{bundle.LibC}
	bundle.BZip2.(*prebuilt.PrebuiltPkg).RuntimeDeps = []build.Pkg{bundle.LibC}

	bundle.GCC.(*prebuilt.PrebuiltPkg).RuntimeDeps = []build.Pkg{
		bundle.LibC, bundle.LinuxHeaders,
		bundle.MPFR, bundle.GMP, bundle.MPC,
		bundle.BinUtils,
	}
	bundle.Make.(*prebuilt.PrebuiltPkg).RuntimeDeps = []build.Pkg{bundle.LibC}
	bundle.M4.(*prebuilt.PrebuiltPkg).RuntimeDeps = []build.Pkg{bundle.LibC}
	if bundle.LibGCC != nil {
		bundle.LibGCC.(*prebuilt.PrebuiltPkg).RuntimeDeps = []build.Pkg{bundle.LibC}
	}
	if bundle.LibStdCXX != nil {
		bundle.LibStdCXX.(*prebuilt.PrebuiltPkg).RuntimeDeps = []build.Pkg{bundle.LibC}
	}

	// Wrap the prebuilt GCC and binutils as their tool package views now that
	// dependency relations are fixed and the *prebuilt.PrebuiltPkg assertions
	// are done.
	hostTriplet := gnu.TargetTriplet(runtime.GOARCH)
	gccRuntimeDeps := []build.Pkg{bundle.LibC}
	if bundle.LibGCC != nil {
		gccRuntimeDeps = append(gccRuntimeDeps, bundle.LibGCC)
	}
	if bundle.LibStdCXX != nil {
		gccRuntimeDeps = append(gccRuntimeDeps, bundle.LibStdCXX)
	}
	bundle.GCC = NewNativeToolchain(bundle.GCC, hostTriplet, gccRuntimeDeps...)
	bundle.BinUtils = NewNativeBinUtils(bundle.BinUtils, hostTriplet)

	return &bundle, nil
}
