// Command clang builds the Clang toolchain bundle from pkgs/build/llvm, serving
// as a harness to test that recipe.
package main

import (
	"flag"
	"fmt"
	"log/slog"
	"runtime"
	"slices"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/cmd/internal/buildcmd"
	"github.com/Tnze/TnzeOS/pkgs/build/gnu"
	"github.com/Tnze/TnzeOS/pkgs/build/llvm"
	"github.com/Tnze/TnzeOS/pkgs/bundles/base"
)

type command struct {
	arch string
}

func (c *command) Flags(fs *flag.FlagSet) {
	fs.StringVar(&c.arch, "arch", runtime.GOARCH, "The arch of the produced clang binaries")
}

func (c *command) Resolve(env *buildcmd.Env) ([]build.Pkg, error) {
	host := gnu.TargetTriplet(runtime.GOARCH)
	targetTriplet := gnu.TargetTriplet(c.arch)

	var targetsToBuild []string
	for _, triple := range []string{host, targetTriplet} {
		backend := llvm.BackendForTriplet(triple)
		if backend == "" {
			return nil, fmt.Errorf("unsupported target triplet %s", triple)
		}
		if !slices.Contains(targetsToBuild, backend) {
			targetsToBuild = append(targetsToBuild, backend)
		}
	}

	hostTools, err := base.FromSource(env.Prebuilts, env.Sources)
	if err != nil {
		return nil, fmt.Errorf("resolve host tools: %w", err)
	}
	hostPkgs := hostTools.HostPkgs()

	clangPkg, err := llvm.FromSource(hostPkgs, hostPkgs, env.Sources, host, targetsToBuild, []llvm.Target{
		{Triple: host},
		{Triple: targetTriplet},
	})
	if err != nil {
		return nil, fmt.Errorf("resolve clang: %w", err)
	}

	tc, ok := clangPkg.LookupToolchain(targetTriplet)
	if !ok {
		return nil, fmt.Errorf("clang bundle does not provide target %s", targetTriplet)
	}
	slog.Info("Clang toolchain resolved",
		"triple", tc.Triple, "CC", tc.CC, "AR", tc.AR,
		"CFLAGS", tc.CFLAGS, "LDFLAGS", tc.LDFLAGS)

	return []build.Pkg{clangPkg}, nil
}

func main() {
	buildcmd.Main("clang", &command{})
}
