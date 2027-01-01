package gcc

import (
	"errors"
	"fmt"

	"github.com/Tnze/TnzeOS/build"
)

// LibGCCPkg packages the shared GCC runtime library (libgcc_s.so.1) from an
// already built GCC package. Multithreaded programs built with GCC need it at
// runtime because glibc's pthread_exit loads the unwinder from libgcc_s.
type LibGCCPkg struct {
	GCC build.Pkg

	Bash      build.Pkg
	CoreUtils build.Pkg
	FindUtils build.Pkg

	// LibC is the runtime C library that libgcc_s itself loads.
	LibC build.Pkg
}

// NewLibGCC creates a libgcc runtime package from gccPkg. libc is the C
// library libgcc_s links against; hostPkgs supplies the build tools used to
// copy the library out of gccPkg.
func NewLibGCC(gccPkg, libc build.Pkg, hostPkgs build.PkgProvider) (*LibGCCPkg, error) {
	var pkg LibGCCPkg
	pkg.GCC = gccPkg
	pkg.LibC = libc
	if err := errors.Join(
		build.Assign(&pkg.Bash, hostPkgs, "bash"),
		build.Assign(&pkg.CoreUtils, hostPkgs, "coreutils"),
		build.Assign(&pkg.FindUtils, hostPkgs, "findutils"),
	); err != nil {
		return nil, fmt.Errorf("failed to fill dependencies for libgcc: %w", err)
	}
	return &pkg, nil
}

// Name implements [build.Pkg].
func (p *LibGCCPkg) Name() string { return "libgcc" }

// Version implements [build.Pkg].
func (p *LibGCCPkg) Version() string { return p.GCC.Version() }

// Category implements [build.Pkg].
func (p *LibGCCPkg) Category() build.PkgCategory { return build.CategoryDefault }

// Evaluate implements [build.Pkg].
func (p *LibGCCPkg) Evaluate(ctx build.BuildContext) error {
	ctx.InstallBuild(p.Bash)
	ctx.InstallBuild(p.CoreUtils)
	ctx.InstallBuild(p.FindUtils)
	ctx.InstallSysroot(p.LibC)

	gccDir, err := ctx.InputPkg(p.GCC, "gcc")
	if err != nil {
		return err
	}

	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	const script = `set -eu
src=$(find "$1/usr" -name 'libgcc_s.so.1' -print -quit)
if [ -z "$src" ]; then
	echo "libgcc_s.so.1 not found in $1" >&2
	exit 1
fi
mkdir -p "$2/usr/lib"
cp -L "$src" "$2/usr/lib/libgcc_s.so.1"
`
	return ctx.Run("install-libgcc", "bash", "-c", script, "install-libgcc", gccDir, ctx.Output())
}

var _ build.Pkg = (*LibGCCPkg)(nil)
