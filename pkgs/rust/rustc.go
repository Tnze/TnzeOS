package rust

import (
	"errors"
	"fmt"
	"path/filepath"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/build/source"
	"github.com/Tnze/TnzeOS/pkgs/gnu"
)

// RustcPkg builds the host rustc compiler and the host standard library.
//
// The target standard libraries for additional targets are separate StdPkg
// packages, mirroring rustup's rustc / rust-std components.
type RustcPkg struct {
	Source build.Pkg
	Stage0 Stage0
	LLVM   build.Pkg

	HostTools

	// RuntimeDeps are installed via InstallSysroot and are what consumers
	// receive through the runtime closure of InstallBuild(rustc).
	RuntimeDeps

	CC build.Toolchain

	// HostTriplet is the Rust triple derived from the host platform triplet,
	// e.g. x86_64-unknown-linux-gnu.
	HostTriplet string
}

// RustcFromSource creates the host rustc package. llvm must provide an
// llvm-config and LLVM libraries with the codegen backends required by rustc.
func RustcFromSource(hostPkgs build.PkgProvider, sourceManager *source.SourceManager, triplets gnu.PlatformTriplets, stage0 Stage0, llvm build.Pkg) (*RustcPkg, error) {
	if err := stage0.validate(); err != nil {
		return nil, fmt.Errorf("rustc: %w", err)
	}
	if llvm == nil {
		return nil, errors.New("rustc: LLVM toolchain is required")
	}
	if triplets.Build != triplets.Host {
		return nil, fmt.Errorf("rustc: cross-compiling the compiler is not supported (build %s, host %s)",
			triplets.Build, triplets.Host)
	}
	if triplets.Target != "" && triplets.Target != triplets.Host {
		return nil, fmt.Errorf("rustc: target %s does not match host %s; use StdFromSource for target std",
			triplets.Target, triplets.Host)
	}
	hostTriple, ok := TripletFromGNU(triplets.Host)
	if !ok {
		return nil, fmt.Errorf("rustc: unsupported host triplet %q", triplets.Host)
	}

	src, err := fetchSource(sourceManager)
	if err != nil {
		return nil, err
	}

	var pkg RustcPkg
	pkg.Source = src
	pkg.Stage0 = stage0
	pkg.LLVM = llvm
	pkg.HostTriplet = hostTriple

	if err := errors.Join(
		build.SelectToolchain(&pkg.CC, hostPkgs, triplets.Host),
		assignHostTools(&pkg.HostTools, hostPkgs),
		assignRuntimeDeps(&pkg.RuntimeDeps, hostPkgs),
	); err != nil {
		return nil, fmt.Errorf("failed to fill dependencies for rustc: %w", err)
	}
	return &pkg, nil
}

// Name implements [build.Pkg].
func (p *RustcPkg) Name() string { return "rustc" }

// Version implements [build.Pkg].
func (p *RustcPkg) Version() string { return p.Source.Version() }

// Category implements [build.Pkg].
func (p *RustcPkg) Category() build.PkgCategory { return build.CategoryDefault }

// Evaluate implements [build.Pkg].
func (p *RustcPkg) Evaluate(ctx build.BuildContext) error {
	p.HostTools.installBuild(ctx)
	if p.CC.ToolchainBundle != nil {
		ctx.InstallBuild(p.CC)
	}
	// LLVM is installed in the build root so llvm-config and its libraries are
	// available in /usr. It is a build-time-only dependency.
	ctx.InstallBuild(p.LLVM)
	// Declare rustc's runtime dependencies. These are what consumers get when
	// they InstallBuild(rustc); the build tools above are not propagated.
	p.RuntimeDeps.installSysroot(ctx)

	// Expose the stage0 toolchain at a private path so `rustc --print sysroot`
	// resolves to its own prefix rather than the whole merged /usr tree.
	stage0RustcDir, err := ctx.InputPkg(p.Stage0.Rustc, "stage0-rustc")
	if err != nil {
		return err
	}
	stage0CargoDir, err := ctx.InputPkg(p.Stage0.Cargo, "stage0-cargo")
	if err != nil {
		return err
	}
	src, err := ctx.WritableInputPkg(p.Source, "src")
	if err != nil {
		return err
	}

	config, err := ctx.InputString(bootstrapConfig{
		hostTriple:    p.HostTriplet,
		targetTriples: []string{p.HostTriplet},
		rustc:         filepath.Join(stage0RustcDir, "usr", "bin", "rustc"),
		cargo:         filepath.Join(stage0CargoDir, "usr", "bin", "cargo"),
		targets: []targetConfig{{
			triple:     p.HostTriplet,
			cc:         p.CC,
			llvmConfig: "/usr/bin/llvm-config",
		}},
	}.String(), "bootstrap.toml")
	if err != nil {
		return err
	}
	setBuildEnv(ctx, config)

	if err := ctx.Run("prepare", "mkdir", "-p", "/build/home", "/build/rust-build"); err != nil {
		return err
	}
	if err := ctx.Run("build-install", "python3", filepath.Join(src, "x.py"),
		"install", "--stage", "1", "--target", p.HostTriplet,
		"compiler/rustc", "library/std",
	); err != nil {
		return err
	}
	return removeInstallerMetadata(ctx, "rustc", "rust-std-"+p.HostTriplet)
}

var _ build.Pkg = (*RustcPkg)(nil)
