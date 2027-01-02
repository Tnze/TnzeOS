package linux

import (
	"fmt"
	"path/filepath"
	"slices"

	"github.com/Tnze/TnzeOS/build"
)

// KernelModulesPkg builds and installs the loadable modules for a kernel built
// by Kernel. The kernel package output contains the prepared object tree, which
// is mounted as a writable input so the module build can continue from it.
type KernelModulesPkg struct {
	Kernel *KernelPkg
}

// Modules returns a package that builds and installs the loadable modules for
// this kernel.
func (k *KernelPkg) Modules() *KernelModulesPkg {
	return &KernelModulesPkg{Kernel: k}
}

// Name implements [build.Pkg].
func (m *KernelModulesPkg) Name() string { return m.Kernel.Name() + "-modules" }

// Version implements [build.Pkg].
func (m *KernelModulesPkg) Version() string { return m.Kernel.Version() }

// Category implements [build.Pkg].
func (m *KernelModulesPkg) Category() build.PkgCategory { return build.CategoryDefault }

// Evaluate implements [build.Pkg].
func (m *KernelModulesPkg) Evaluate(ctx build.BuildContext) error {
	if m.Kernel == nil {
		return fmt.Errorf("linux: KernelModulesPkg has no KernelPkg")
	}
	k := m.Kernel
	if k.Target != "" && (k.CrossCC == nil || k.CrossBinUtils == nil) {
		return fmt.Errorf("linux: Target is %q but CrossCC/CrossBinUtils are not set", k.Target)
	}

	k.installBuildDeps(ctx)
	src, err := ctx.InputPkg(k.Source, "source")
	if err != nil {
		return err
	}
	obj, err := ctx.WritableInputPkg(k, "linux")
	if err != nil {
		return err
	}
	k.setupEnv(ctx)
	makeArgs := []string{"make", "-C", src, "O=" + obj, "ARCH=" + k.arch()}
	if k.Target != "" {
		makeArgs = append(makeArgs, "CROSS_COMPILE="+k.Target+"-")
	}
	if k.LLVM {
		makeArgs = append(makeArgs, "LLVM=1", "LLVM_IAS=1")
	}
	makeArgs = append(makeArgs, k.MakeArgs...)

	if err := ctx.Run("make-modules", slices.Concat(makeArgs, []string{"modules"})...); err != nil {
		return fmt.Errorf("linux: build modules: %w", err)
	}
	installRoot := filepath.Join(ctx.Output(), "usr")
	if err := ctx.Run("make-install", slices.Concat(makeArgs, []string{"INSTALL_MOD_PATH=" + installRoot, "modules_install"})...); err != nil {
		return fmt.Errorf("linux: install modules: %w", err)
	}
	// modules_install links <release>/build and <release>/source back to the
	// kernel object tree. The links do not belong in the modules output.
	modulesDir := filepath.Join(installRoot, "lib", "modules")
	if err := ctx.Run("clean-module-links", "find", modulesDir,
		"-type", "l", "(", "-name", "build", "-o", "-name", "source", ")", "-delete",
	); err != nil {
		return fmt.Errorf("linux: clean module links: %w", err)
	}
	return nil
}

var _ build.Pkg = (*KernelModulesPkg)(nil)
