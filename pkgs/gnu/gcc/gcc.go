package gcc

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/build/source"
)

const (
	// languages are the front ends enabled in the compiler. C++ is required by
	// build systems such as binutils' gprofng.
	defaultLanguages = "c,c++"
)

// https://gcc.gnu.org/pub/gcc/releases/gcc-16.2.0/gcc-16.2.0.tar.xz

// GCCPkg builds a compiler using the same Canadian-cross layout for every
// target, including a native one. Three directory trees are involved:
//
//   - the build tools, mounted at / from the package's build dependencies;
//   - the target sysroot, mounted at /sysroot from LibC and LinuxHeaders;
//   - the host sysroot, merged by [sysrootPkg] and exposed with ctx.Input.
//
// The host sysroot is what the compiler binary itself links against. Keeping it
// separate from the target sysroot makes the recipe identical when the host and
// target triplets actually differ.
type GCCPkg struct {
	Source build.Pkg `dep-type:"input"`

	Bash      build.Pkg `dep-type:"build" dep-name:"bash"`
	BinUtils  build.Pkg `dep-type:"build" dep-name:"binutils"`
	CoreUtils build.Pkg `dep-type:"build" dep-name:"coreutils"`
	DiffUtils build.Pkg `dep-type:"build" dep-name:"diffutils"`
	FindUtils build.Pkg `dep-type:"build" dep-name:"findutils"`
	UtilLinux build.Pkg `dep-type:"build" dep-name:"util-linux"`

	GAwk build.Pkg `dep-type:"build" dep-name:"gawk"`
	Grep build.Pkg `dep-type:"build" dep-name:"grep"`
	Sed  build.Pkg `dep-type:"build" dep-name:"sed"`

	M4   build.Pkg `dep-type:"build" dep-name:"m4"`
	Make build.Pkg `dep-type:"build" dep-name:"make"`
	Tar  build.Pkg `dep-type:"build" dep-name:"tar"`

	// BuildCC is the compiler that runs on the build machine and produces the
	// host binaries.
	BuildCC build.CCPkg `dep-type:"build" dep-name:"gcc|clang"`

	// Host sysroot members: the libraries the compiler itself links against.
	HostGMP  build.Pkg `dep-type:"sysroot" dep-name:"gmp"`
	HostMPFR build.Pkg `dep-type:"sysroot" dep-name:"mpfr"`
	HostMPC  build.Pkg `dep-type:"sysroot" dep-name:"mpc"`

	// Runtime deps are mounted at / when another package uses this compiler as
	// a build dependency, so the compiler and its shared libraries can run.
	HostLibC      build.Pkg `dep-type:"runtime" dep-name:"glibc|musl"`
	RuntimeGMP    build.Pkg `dep-type:"runtime" dep-name:"gmp"`
	RuntimeMPFR   build.Pkg `dep-type:"runtime" dep-name:"mpfr"`
	RuntimeMPC    build.Pkg `dep-type:"runtime" dep-name:"mpc"`
	CrossBinUtils build.Pkg `dep-type:"build" dep-name:"binutils"`

	// HostSysroot merges the host sysroot members into a single input
	// directory exposed with [build.BuildContext.Input].
	HostSysroot build.Pkg `dep-type:"input"`

	// Build, Host and Target are the GNU triplets of the build machine, the
	// machine the compiler runs on, and the machine it generates code for.
	Build  string
	Host   string
	Target string

	Languages          string
	ExtraConfigureArgs []string
}

func FromSource(buildPkgs, hostPkgs, targetPkgs build.PkgProvider, sourceManager *source.SourceManager) (*GCCPkg, error) {
	source, err := sourceManager.Fetch("gcc")
	if err != nil {
		return nil, fmt.Errorf("failed to fetch source code for gcc: %w", err)
	}

	var pkg GCCPkg
	pkg.Source = source
	pkg.Languages = defaultLanguages
	// Set a placeholder so FillDeps skips the manually filled input dependency.
	pkg.HostSysroot = &sysrootPkg{Name: "gcc-host-sysroot"}

	if err := build.FillDeps(buildPkgs, hostPkgs, &pkg); err != nil {
		return nil, fmt.Errorf("failed to fill dependencies for gcc: %w", err)
	}

	var sysrootPkgs struct {
		LibC         build.Pkg `dep-type:"runtime" dep-name:"glibc"`
		LinuxHeaders build.Pkg `dep-type:"runtime" dep-name:"linux-headers"`
		// GMP          build.Pkg `dep-type:"runtime" dep-name:"gmp"`
		// MPFR         build.Pkg `dep-type:"runtime" dep-name:"mpfr"`
		// MPC          build.Pkg `dep-type:"runtime" dep-name:"mpc"`
	}

	if err := build.FillDeps(buildPkgs, targetPkgs, &sysrootPkgs); err != nil {
		return nil, fmt.Errorf("failed to fill sysroot: %w", err)
	}

	// The host sysroot reuses the target packages because the compiler runs on
	// the host machine, which is the target machine here.
	pkg.HostSysroot = &sysrootPkg{
		Name: "gcc-host-sysroot",
		Packages: []build.Pkg{
			sysrootPkgs.LibC,
			sysrootPkgs.LinuxHeaders,
			// sysrootPkgs.GMP,
			// sysrootPkgs.MPFR,
			// sysrootPkgs.MPC,
		},
	}
	if err := build.FillDeps(buildPkgs, hostPkgs, pkg.HostSysroot); err != nil {
		return nil, fmt.Errorf("failed to fill dependencies for gcc host sysroot: %w", err)
	}

	return &pkg, nil
}

// Descriptor implements [build.Pkg].
func (g *GCCPkg) Descriptor() *build.PkgDesc {
	desc := build.Descriptor("gcc", g.Source.Descriptor().Version, build.CategoryDefault, g)
	desc.Config += strings.Join([]string{g.Build, g.Host, g.Target, g.Languages}, "-")
	desc.Config += strings.Join(g.ExtraConfigureArgs, "-")
	return desc
}

// Evaluate implements [build.Pkg].
func (g *GCCPkg) Evaluate(ctx build.BuildContext) error {
	src, err := ctx.Input(build.OutputPath(g.Source))
	if err != nil {
		return err
	}

	hostSysroot, err := ctx.Input(build.OutputPath(g.HostSysroot))
	if err != nil {
		return err
	}
	hostSysroot = filepath.Join(ctx.WorkDir(), hostSysroot)

	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	ctx.SetEnv("LD_LIBRARY_PATH", "/usr/lib64:/usr/lib")
	ctx.SetEnv("MAKEFLAGS", "--jobserver-auth=fifo:"+ctx.JobServer())

	args := []string{
		filepath.Join(src, "configure"),
		"--prefix=/usr",
	}
	if len(g.Build) > 0 {
		args = append(args, "--build="+g.Build)
	}
	if len(g.Host) > 0 {
		args = append(args, "--host="+g.Host)
	}
	if len(g.Target) > 0 {
		args = append(args, "--target="+g.Target)
	}
	args = append(args,
		"--with-build-sysroot="+hostSysroot,
		"--with-gmp=/sysroot/usr",
		"--with-mpfr=/sysroot/usr",
		"--with-mpc=/sysroot/usr",
		"--enable-languages="+g.Languages,
		// "--disable-bootstrap",
		"--disable-multilib",
		"--disable-nls",
		"--disable-libsanitizer",
	)
	args = append(args, g.ExtraConfigureArgs...)

	if err := ctx.Run(args...); err != nil {
		return err
	}
	if err := ctx.Run("make"); err != nil {
		return err
	}
	return ctx.Run("make", "install", "DESTDIR="+ctx.Output())
}

// CC implements [build.CCPkg]
func (g *GCCPkg) CC() string {
	return g.Target + "-gcc"
}

var _ build.Pkg = (*GCCPkg)(nil)
