package rust

import (
	"errors"
	"fmt"
	"path/filepath"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/build/source"
	"github.com/Tnze/TnzeOS/pkgs/gnu"
)

// StdPkg builds the standard library for one target using an already built
// host rustc and Cargo. It is the cross-compilation target component.
type StdPkg struct {
	Source   build.Pkg
	Compiler build.Pkg
	Cargo    build.Pkg

	HostTools

	HostCC   build.Toolchain
	TargetCC build.Toolchain

	// LibC provides the target libc headers, libraries and startup objects.
	LibC build.Pkg
	// LinuxHeaders is included in the target sysroot when available.
	LinuxHeaders build.Pkg

	// Sysroot is a staging package that merges LibC and LinuxHeaders into a
	// target sysroot tree. It is mounted via InputPkg at /sysroot so these
	// target packages are not declared as StdPkg's runtime dependencies.
	Sysroot build.Pkg

	HostTriplet   string
	TargetTriplet string
}

// StdFromSource creates the standard library package for triplets.Target.
// triplets.Build and triplets.Host identify the machine running rustc; the
// compiler and cargo packages must have been built for it.
func StdFromSource(hostPkgs, targetPkgs build.PkgProvider, sourceManager *source.SourceManager, triplets gnu.PlatformTriplets, compiler, cargo build.Pkg) (*StdPkg, error) {
	if compiler == nil {
		return nil, errors.New("rust-std: compiler package is required")
	}
	if cargo == nil {
		return nil, errors.New("rust-std: cargo package is required")
	}
	if triplets.Build != triplets.Host {
		return nil, fmt.Errorf("rust-std: cross-compiling the compiler is not supported (build %s, host %s)",
			triplets.Build, triplets.Host)
	}
	if triplets.Target == "" {
		return nil, errors.New("rust-std: target triplet is required")
	}
	if triplets.Target == triplets.Host {
		return nil, fmt.Errorf("rust-std: target %s is the host; the host std is part of rustc",
			triplets.Target)
	}
	hostTriple, ok := TripletFromGNU(triplets.Host)
	if !ok {
		return nil, fmt.Errorf("rust-std: unsupported host triplet %q", triplets.Host)
	}
	targetTriple, ok := TripletFromGNU(triplets.Target)
	if !ok {
		return nil, fmt.Errorf("rust-std: unsupported target triplet %q", triplets.Target)
	}

	src, err := fetchSource(sourceManager)
	if err != nil {
		return nil, err
	}

	var pkg StdPkg
	pkg.Source = src
	pkg.Compiler = compiler
	pkg.Cargo = cargo
	pkg.HostTriplet = hostTriple
	pkg.TargetTriplet = targetTriple

	if err := errors.Join(
		build.SelectToolchain(&pkg.HostCC, hostPkgs, triplets.Host),
		build.SelectToolchain(&pkg.TargetCC, hostPkgs, triplets.Target),
		assignHostTools(&pkg.HostTools, hostPkgs),
		build.Assign(&pkg.LibC, targetPkgs, "glibc|musl"),
		build.AssignOptional(&pkg.LinuxHeaders, targetPkgs, "linux-headers"),
	); err != nil {
		return nil, fmt.Errorf("failed to fill dependencies for rust-std %s: %w", targetTriple, err)
	}
	pkg.Sysroot = &sysrootPkg{
		name:         "rust-sysroot-" + targetTriple,
		version:      src.Version(),
		LibC:         pkg.LibC,
		LinuxHeaders: pkg.LinuxHeaders,
		CoreUtils:    pkg.HostTools.CoreUtils,
	}
	return &pkg, nil
}

// Name implements [build.Pkg]. The target is part of the name so that
// different target std packages do not collide in package providers.
func (p *StdPkg) Name() string { return "rust-std-" + p.TargetTriplet }

// Version implements [build.Pkg].
func (p *StdPkg) Version() string { return p.Source.Version() }

// Category implements [build.Pkg].
func (p *StdPkg) Category() build.PkgCategory { return build.CategoryDefault }

// Evaluate implements [build.Pkg].
func (p *StdPkg) Evaluate(ctx build.BuildContext) error {
	p.HostTools.installBuild(ctx)
	if p.HostCC.ToolchainBundle != nil {
		ctx.InstallBuild(p.HostCC)
	}
	if p.TargetCC.ToolchainBundle != nil {
		ctx.InstallBuild(p.TargetCC)
	}
	// Mount the target sysroot privately instead of declaring LibC as a
	// runtime dependency: StdPkg is a host-side artifact and its runtime
	// closure must not push the target libc into a consumer's host root.
	if _, err := ctx.InputPkg(p.Sysroot, "/sysroot"); err != nil {
		return err
	}
	compilerDir, err := ctx.InputPkg(p.Compiler, "compiler")
	if err != nil {
		return err
	}
	cargoDir, err := ctx.InputPkg(p.Cargo, "cargo")
	if err != nil {
		return err
	}
	src, err := ctx.WritableInputPkg(p.Source, "src")
	if err != nil {
		return err
	}

	config, err := ctx.InputString(bootstrapConfig{
		hostTriple:    p.HostTriplet,
		targetTriples: []string{p.TargetTriplet},
		rustc:         filepath.Join(compilerDir, "usr", "bin", "rustc"),
		cargo:         filepath.Join(cargoDir, "usr", "bin", "cargo"),
		targets: []targetConfig{
			{
				triple: p.HostTriplet,
				cc:     p.HostCC,
			},
			{
				triple: p.TargetTriplet,
				cc:     p.TargetCC,
			},
		},
	}.String(), "bootstrap.toml")
	if err != nil {
		return err
	}
	setBuildEnv(ctx, config)

	if err := ctx.Run("prepare", "mkdir", "-p", "/build/home", "/build/rust-build"); err != nil {
		return err
	}
	if err := ctx.Run("build-std", "python3", filepath.Join(src, "x.py"),
		"build", "--stage", "0", "--target", p.TargetTriplet,
		"library/std",
	); err != nil {
		return err
	}

	// x.py links the freshly built target libraries into the stage0 sysroot.
	sysrootTarget := filepath.Join("/build/rust-build", p.HostTriplet,
		"stage0-sysroot", "lib", "rustlib", p.TargetTriplet)
	outRustlib := filepath.Join(ctx.Output(), "usr", "lib", "rustlib")
	if err := ctx.Run("install-std", "mkdir", "-p", outRustlib); err != nil {
		return err
	}
	return ctx.Run("install-std", "cp", "-a", sysrootTarget, outRustlib)
}

var _ build.Pkg = (*StdPkg)(nil)

// sysrootPkg merges the target libc and kernel headers into one directory tree
// suitable for mounting at /sysroot. It is only a build-time staging package.
type sysrootPkg struct {
	name, version      string
	LibC, LinuxHeaders build.Pkg
	CoreUtils          build.Pkg
}

func (s *sysrootPkg) Name() string                { return s.name }
func (s *sysrootPkg) Version() string             { return s.version }
func (s *sysrootPkg) Category() build.PkgCategory { return build.CategoryDefault }

func (s *sysrootPkg) Evaluate(ctx build.BuildContext) error {
	ctx.InstallBuild(s.CoreUtils)
	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")

	out := ctx.Output()
	if err := ctx.Run("prepare", "mkdir", "-p", out); err != nil {
		return err
	}
	libc, err := ctx.InputPkg(s.LibC, "libc")
	if err != nil {
		return err
	}
	if err := ctx.Run("copy-libc", "cp", "-a", libc+"/.", out+"/"); err != nil {
		return err
	}
	if s.LinuxHeaders != nil {
		headers, err := ctx.InputPkg(s.LinuxHeaders, "linux-headers")
		if err != nil {
			return err
		}
		if err := ctx.Run("copy-headers", "cp", "-a", headers+"/.", out+"/"); err != nil {
			return err
		}
	}
	return nil
}

var _ build.Pkg = (*sysrootPkg)(nil)
