package bootstrap

import (
	"reflect"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/bundles/base"
	"github.com/Tnze/TnzeOS/bundles/common"
)

// Options configures the bootstrap package set.
type Options struct {
	// Arch is the architecture of the host being bootstrapped. Empty means the
	// architecture this command runs on. See [ArchInfo] for accepted names.
	Arch string
	// Build is the GNU triplet of the machine that runs the build, for example
	// "x86_64-pc-linux-gnu". Empty or an architecture equal to Arch means a
	// native build. Any other value selects a Canadian cross: the prebuilt set
	// is produced for Arch, but compiled on Build.
	Build string
}

// New builds and fills the bootstrap package set. It returns the packages
// together with the prebuilt identities they are published under. Packing those
// outputs into a tarball is the caller's job.
func New(prebuilts *common.HostPrebuiltPkgs, opts Options) ([]Publication, error) {
	arch, err := ArchInfo(opts.Arch)
	if err != nil {
		return nil, err
	}

	p := newPackages(arch)
	if opts.Build == "" || BuildArch(opts.Build) == arch.GNUName {
		// Native build: the prebuilt set is built with itself.
		if err := p.Fill(prebuilts); err != nil {
			return nil, err
		}
		return p.publications(prebuilts, nil), nil
	}

	// Canadian cross: create the target cross toolchain first, then build the
	// whole prebuilt set with it.
	if err := p.fillSources(prebuilts); err != nil {
		return nil, err
	}
	cross, err := makeCrossBase(prebuilts, p, arch, opts.Build)
	if err != nil {
		return nil, err
	}
	configureCross(prebuilts, p, cross, arch, opts.Build)
	if err := p.fillDependencies(cross, prebuilts, p); err != nil {
		return nil, err
	}
	return p.publications(prebuilts, cross.Toolchain), nil
}

// makeCrossBase builds the cross toolchain targeting arch on the build machine
// and returns an environment whose host bundle also contains the build-machine
// compiler and perl, which Canadian cross builds need for their helper
// programs.
func makeCrossBase(
	prebuilts *common.HostPrebuiltPkgs,
	p *Packages,
	arch Arch,
	buildTriplet string,
) (*base.Base, error) {
	env, err := base.New(prebuilts, base.Options{
		Kind:       base.GLibC,
		Target:     arch.Triplet(),
		KernelArch: arch.KernelArch,
		Build:      buildTriplet,
		// The produced native compiler must be able to rebuild C++ code, such
		// as binutils' gprofng, so the cross toolchain needs g++ too.
		Languages: "c,c++",
		Sources: base.Sources{
			Binutils: p.BinUtils.Source,
			GCC:      p.GCC.Source,
			LibC:     p.GLibC.Source,
			Linux:    p.LinuxHeaders.Source,
			Rsync:    p.Rsync.Source,
		},
	})
	if err != nil {
		return nil, err
	}
	// The cross base only installs the cross compiler. Add the build machine's
	// native compiler and perl so CC_FOR_BUILD and configure scripts that run
	// perl work.
	env.Host.Packages = append(env.Host.Packages, &prebuilts.GCC, &prebuilts.Perl)
	return env, nil
}

// configureCross sets the cross fields and explicit dependencies of every
// package produced for arch on the build machine.
func configureCross(
	prebuilts *common.HostPrebuiltPkgs,
	p *Packages,
	cross *base.Base,
	arch Arch,
	buildTriplet string,
) {
	tc := cross.Toolchain
	target := arch.Triplet()

	for _, pkg := range p.all() {
		setStringField(pkg, "Target", target)
		setStringField(pkg, "Build", buildTriplet)
	}

	// binutils must run on the target machine, so it is a Canadian cross even
	// though the compiler that produces it runs on the build machine.
	p.BinUtils.Host = target

	// The package list builds a native compiler that runs on the target. Its
	// target runtime libraries are produced by the cross compiler.
	p.GCC.CC = tc.GCC
	p.GCC.TargetBinUtils = tc.Binutils
	p.GCC.BuildCC = &prebuilts.GCC
	p.GCC.LibC = tc.LibC
	p.GCC.LinuxHeaders = tc.Headers
	p.GCC.GMP = p.GMP
	p.GCC.MPFR = p.MPFR
	p.GCC.MPC = p.MPC

	// The math libraries are target packages too: GCC links its target cc1
	// against them, and they are published for the prebuilt set.
	p.MPFR.GMP = p.GMP
	p.MPC.GMP = p.GMP
	p.MPC.MPFR = p.MPFR

	// Packages that run build-time helper programs need explicit wiring because
	// those dependency fields have no dep-name.
	p.Bash.CC = tc.GCC
	p.Bash.TargetBinUtils = tc.Binutils
	p.Bash.BuildCC = &prebuilts.GCC
	p.Bash.LibC = tc.LibC
	p.Bash.KernelHeaders = tc.Headers

	p.CoreUtils.CC = tc.GCC
	p.CoreUtils.TargetBinUtils = tc.Binutils
	p.CoreUtils.BuildCC = &prebuilts.GCC
	p.CoreUtils.LibC = tc.LibC
	p.CoreUtils.KernelHeaders = tc.Headers

	// ncurses installs its terminfo database by running tic. Use the build
	// machine's tic, since the target one cannot run here.
	p.NCurses.HostTic = &prebuilts.NCurses

	// Python cannot run the target interpreter during a cross build, so it
	// uses the build machine's interpreter for bytecode compilation.
	p.Python.BuildPython = &prebuilts.Python
}

// setStringField assigns value to the named string field of pkg when it exists.
// Packages that need no target settings simply do not declare the field.
func setStringField(pkg build.Pkg, name, value string) {
	v := reflect.ValueOf(pkg)
	if v.Kind() != reflect.Pointer || v.IsNil() {
		return
	}
	field := v.Elem().FieldByName(name)
	if field.IsValid() && field.Kind() == reflect.String && field.CanSet() {
		field.SetString(value)
	}
}
