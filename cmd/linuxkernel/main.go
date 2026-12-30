// Command linuxkernel builds a Linux kernel with the Clang toolchain built
// from source, serving as a harness to test the kernel recipe.
package main

import (
	"flag"
	"fmt"
	"runtime"
	"strings"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/cmd/internal/buildcmd"
)

type stringList []string

func (s *stringList) String() string     { return strings.Join(*s, ",") }
func (s *stringList) Set(v string) error { *s = append(*s, v); return nil }

type command struct {
	arch               string
	defconfig          string
	configFile         string
	modules            bool
	outOfTreeModuleDir string
	configOptions      stringList
}

func (c *command) Flags(fs *flag.FlagSet) {
	fs.StringVar(&c.arch, "arch", runtime.GOARCH, "The target arch")
	fs.StringVar(&c.defconfig, "defconfig", "x86_64_defconfig", "Kernel defconfig name")
	fs.StringVar(&c.configFile, "config-file", "", "Path to a complete .config file relative to the target directory")
	fs.BoolVar(&c.modules, "modules", false, "Build and install loadable kernel modules")
	fs.StringVar(&c.outOfTreeModuleDir, "out-of-tree-module", "", "Path to an out-of-tree kernel module source directory")
	fs.Var(&c.configOptions, "config-option", "Extra Kconfig line, e.g. CONFIG_KERNEL_XZ=y (repeatable)")
}

func (c *command) Resolve(env *buildcmd.Env) ([]build.Pkg, error) {
	kernelPkg, err := newKernelPkg(env.Prebuilts, env.Sources, c.arch, kernelOptions{
		Defconfig:     c.defconfig,
		ConfigFile:    c.configFile,
		ConfigOptions: c.configOptions,
	})
	if err != nil {
		return nil, fmt.Errorf("resolve kernel packages: %w", err)
	}

	pkgs := []build.Pkg{kernelPkg.Image()}
	if c.modules {
		pkgs = append(pkgs, kernelPkg.Modules())
	}
	if c.outOfTreeModuleDir != "" {
		moduleSrc := &localDirPkg{Dir: c.outOfTreeModuleDir, Base: env.Prebuilts.CoreUtils}
		pkgs = append(pkgs, kernelPkg.OutOfTreeModules(moduleSrc))
	}
	return pkgs, nil
}

func main() {
	buildcmd.Main("linuxkernel", &command{})
}
