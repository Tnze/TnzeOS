package gcc

import (
	"fmt"
	"path"

	"github.com/Tnze/TnzeOS/build"
)

const (
	// gccRuntimeStageDir holds the standardized target runtime payloads
	// produced while the GCC build tree is still available. The libgcc and
	// libstdcxx packages derive their outputs from these directories instead
	// of keeping a copy of the full build tree.
	gccRuntimeStageDir = ".gcc-runtime"
	gccLibGCCStage     = "libgcc"
	gccLibStdCXXStage  = "libstdcxx"
)

// stageTargetRuntime installs the target libgcc and libstdc++ payloads into
// fixed staging directories under the gcc output. Install-time make variable
// overrides put them in the standard rootfs layout without changing the
// configuration of the full gcc install.
func (g *GCCPkg) stageTargetRuntime(ctx build.BuildContext) error {
	if g.libGCC != nil {
		stage := path.Join(ctx.Output(), gccRuntimeStageDir, gccLibGCCStage)
		// install-target-libgcc is a single Makefile that installs directly
		// (its multilib dispatcher is disabled). Override the install
		// destinations so the shared library lands in /usr/lib instead of the
		// multilib lib64 directory, while support files stay in
		// /usr/lib/gcc/<target>/<version>.
		if err := ctx.Run("stage-libgcc",
			"make",
			"-C", path.Join(ctx.WorkDir(), g.PlatformTriplets.Target, "libgcc"),
			"install",
			"DESTDIR="+stage,
			"slibdir=/usr/lib",
			"MULTIOSSUBDIR=",
		); err != nil {
			return err
		}
	}

	if g.libStdCXX != nil {
		stage := path.Join(ctx.Output(), gccRuntimeStageDir, gccLibStdCXXStage)
		root := path.Join(ctx.WorkDir(), g.PlatformTriplets.Target, "libstdc++-v3")
		version := g.Version()
		// The top-level libstdc++ install recurses with MAKEOVERRIDES cleared
		// and its install-target-libstdc++-v3 target also pulls in libgcc.
		// Invoke the subdirectories that actually install files directly so
		// command-line destination overrides reach every install recipe.
		// doc/po/testsuite and src subdirectories have no install actions with
		// --disable-nls and --disable-multilib.
		for _, step := range []struct {
			desc string
			dir  string
		}{
			{"stage-libstdcxx-include", path.Join(root, "include")},
			{"stage-libstdcxx-supc++", path.Join(root, "libsupc++")},
			{"stage-libstdcxx-src", path.Join(root, "src")},
		} {
			if err := ctx.Run(step.desc,
				"make",
				"-C", step.dir,
				"install",
				"DESTDIR="+stage,
				"gxx_include_dir=/usr/include/c++/"+version,
				"toolexeclibdir=/usr/lib",
			); err != nil {
				return err
			}
		}
	}
	return nil
}

// copyRuntimeStage copies one staged target runtime subtree out of the gcc
// package output.
func (g *GCCPkg) copyRuntimeStage(ctx build.BuildContext, desc, stage string) error {
	if g.CoreUtils == nil {
		return fmt.Errorf("gcc: missing coreutils for target runtime package")
	}
	ctx.InstallBuild(g.CoreUtils)
	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	if _, err := ctx.InputPkg(g, "/gcc"); err != nil {
		return err
	}
	src := path.Join("/gcc", gccRuntimeStageDir, stage)
	return ctx.Run(desc, "cp", "-a", src+"/.", ctx.Output())
}

// libGCCPkg packages the target libgcc runtime and support files (shared
// library, static archives, crt objects and unwind.h) in the standard rootfs
// layout under /usr/lib.
type libGCCPkg struct {
	gcc *GCCPkg
}

// Name implements [build.Pkg].
func (p *libGCCPkg) Name() string { return "libgcc" }

// Version implements [build.Pkg].
func (p *libGCCPkg) Version() string { return p.gcc.Version() }

// Category implements [build.Pkg].
func (p *libGCCPkg) Category() build.PkgCategory { return build.CategoryDefault }

// Evaluate implements [build.Pkg].
func (p *libGCCPkg) Evaluate(ctx build.BuildContext) error {
	return p.gcc.copyRuntimeStage(ctx, "install-libgcc", gccLibGCCStage)
}

var _ build.Pkg = (*libGCCPkg)(nil)

// libStdCXXPkg packages the target libstdc++ library and C++ headers in the
// standard rootfs layout under /usr/lib and /usr/include/c++/<version>.
type libStdCXXPkg struct {
	gcc *GCCPkg
}

// Name implements [build.Pkg].
func (p *libStdCXXPkg) Name() string { return "libstdcxx" }

// Version implements [build.Pkg].
func (p *libStdCXXPkg) Version() string { return p.gcc.Version() }

// Category implements [build.Pkg].
func (p *libStdCXXPkg) Category() build.PkgCategory { return build.CategoryDefault }

// Evaluate implements [build.Pkg].
func (p *libStdCXXPkg) Evaluate(ctx build.BuildContext) error {
	return p.gcc.copyRuntimeStage(ctx, "install-libstdcxx", gccLibStdCXXStage)
}

var _ build.Pkg = (*libStdCXXPkg)(nil)
