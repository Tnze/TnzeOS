package rust

import (
	"errors"
	"fmt"
	"path/filepath"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/build/source"
	"github.com/Tnze/TnzeOS/pkgs/gnu"
)

// CargoPkg builds Cargo from the rustc source tree using the stage0
// toolchain. It does not depend on the new rustc package.
type CargoPkg struct {
	Source build.Pkg
	Stage0 Stage0

	HostTools

	// RuntimeDeps are installed via InstallSysroot and are what consumers
	// receive through the runtime closure of InstallBuild(cargo).
	RuntimeDeps

	CC build.Toolchain

	HostTriplet string
}

// CargoFromSource creates the Cargo package.
func CargoFromSource(hostPkgs build.PkgProvider, sourceManager *source.SourceManager, triplets gnu.PlatformTriplets, stage0 Stage0) (*CargoPkg, error) {
	if err := stage0.validate(); err != nil {
		return nil, fmt.Errorf("cargo: %w", err)
	}
	if triplets.Build != triplets.Host {
		return nil, fmt.Errorf("cargo: cross-compiling cargo is not supported (build %s, host %s)",
			triplets.Build, triplets.Host)
	}
	if triplets.Target != "" && triplets.Target != triplets.Host {
		return nil, fmt.Errorf("cargo: target %s does not match host %s", triplets.Target, triplets.Host)
	}
	hostTriple, ok := TripletFromGNU(triplets.Host)
	if !ok {
		return nil, fmt.Errorf("cargo: unsupported host triplet %q", triplets.Host)
	}

	src, err := fetchSource(sourceManager)
	if err != nil {
		return nil, err
	}

	var pkg CargoPkg
	pkg.Source = src
	pkg.Stage0 = stage0
	pkg.HostTriplet = hostTriple

	if err := errors.Join(
		build.SelectToolchain(&pkg.CC, hostPkgs, triplets.Host),
		assignHostTools(&pkg.HostTools, hostPkgs),
		assignRuntimeDeps(&pkg.RuntimeDeps, hostPkgs),
	); err != nil {
		return nil, fmt.Errorf("failed to fill dependencies for cargo: %w", err)
	}
	return &pkg, nil
}

// Name implements [build.Pkg].
func (p *CargoPkg) Name() string { return "cargo" }

// Version implements [build.Pkg].
func (p *CargoPkg) Version() string { return p.Source.Version() }

// Category implements [build.Pkg].
func (p *CargoPkg) Category() build.PkgCategory { return build.CategoryDefault }

// Evaluate implements [build.Pkg].
func (p *CargoPkg) Evaluate(ctx build.BuildContext) error {
	p.HostTools.installBuild(ctx)
	if p.CC.ToolchainBundle != nil {
		ctx.InstallBuild(p.CC)
	}
	p.RuntimeDeps.installSysroot(ctx)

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
			triple: p.HostTriplet,
			cc:     p.CC,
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
		"cargo",
	); err != nil {
		return err
	}
	return removeInstallerMetadata(ctx, "cargo")
}

var _ build.Pkg = (*CargoPkg)(nil)
