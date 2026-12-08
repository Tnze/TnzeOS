package gcc

import (
	"fmt"

	"github.com/Tnze/TnzeOS/build"
)

// sysrootPkg merges the outputs of several packages into one directory.
//
// GCC takes a single path for --with-build-sysroot, so the host sysroot
// packages are merged into one input directory instead of being mounted
// separately. Members are merged in order, with later members overriding
// earlier ones, matching the overlay precedence the executor uses.
type sysrootPkg struct {
	Name   string
	Inputs struct {
		// When building with --without-headers, allowed to without this dep
		LibC         build.Pkg `dep-type:"runtime,optional" dep-name:"glibc"`
		LinuxHeaders build.Pkg `dep-type:"runtime" dep-name:"linux-headers"`
	}

	Bash      build.Pkg `dep-type:"build" dep-name:"bash"`
	CoreUtils build.Pkg `dep-type:"build" dep-name:"coreutils"`
}

func (s *sysrootPkg) Packages() []build.Pkg {
	var pkgs []build.Pkg
	if s.Inputs.LibC != nil {
		pkgs = append(pkgs, s.Inputs.LibC)
	}
	pkgs = append(pkgs, s.Inputs.LinuxHeaders)
	return pkgs
}

// Descriptor implements [build.Pkg].
func (s *sysrootPkg) Descriptor() *build.PkgDesc {
	desc := build.Descriptor(s.Name, "1", build.CategoryDefault, s)
	desc.InputDeps = append(desc.InputDeps, s.Packages()...)
	return desc
}

// Evaluate implements [build.Pkg].
func (s *sysrootPkg) Evaluate(ctx build.BuildContext) error {
	inputs := s.Packages()
	if len(inputs) == 0 {
		return nil
	}

	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	ctx.SetEnv("LD_LIBRARY_PATH", "/usr/lib64:/usr/lib")

	// `cp -a SRC/. DST/` merges the tree at SRC into DST without nesting it
	// under DST/SRC. Passing several sources at once applies them in order.
	args := make([]string, 0, len(inputs)+1)
	args = append(args, "-a")
	for _, pkg := range inputs {
		src, err := ctx.Input(build.OutputPath(pkg))
		if err != nil {
			return fmt.Errorf("%s: expose %s: %w", s.Name, build.FullName(pkg), err)
		}
		args = append(args, src+"/.")
	}
	args = append(args, ctx.Output())

	return ctx.Run(append([]string{"cp"}, args...)...)
}

var _ build.Pkg = (*sysrootPkg)(nil)
