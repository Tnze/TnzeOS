package linux

import (
	"fmt"
	"path/filepath"
	"slices"

	"github.com/Tnze/TnzeOS/build"
)

// KernelOutOfTreeModulesPkg builds and installs out-of-tree kernel modules
// against the kernel build tree produced by Kernel. It is a sibling of
// [KernelImagePkg] and [KernelModulesPkg].
type KernelOutOfTreeModulesPkg struct {
	Kernel *KernelPkg
	// Source is a package whose output directory contains the out-of-tree
	// module source tree (Kbuild/Makefile and source files).
	Source build.Pkg
	// PkgName overrides the package name. It defaults to
	// Source.Name()+"-modules".
	PkgName string
	// InstallModDir sets INSTALL_MOD_DIR. Leave empty for the kernel default
	// ("updates").
	InstallModDir string
}

// OutOfTreeModules returns a package that builds and installs the out-of-tree
// modules provided by source for this kernel.
func (k *KernelPkg) OutOfTreeModules(source build.Pkg) *KernelOutOfTreeModulesPkg {
	return &KernelOutOfTreeModulesPkg{Kernel: k, Source: source}
}

// Name implements [build.Pkg].
func (m *KernelOutOfTreeModulesPkg) Name() string {
	if m.PkgName != "" {
		return m.PkgName
	}
	return m.Source.Name() + "-modules"
}

// Version implements [build.Pkg].
func (m *KernelOutOfTreeModulesPkg) Version() string { return m.Source.Version() }

// Category implements [build.Pkg].
func (m *KernelOutOfTreeModulesPkg) Category() build.PkgCategory { return build.CategoryDefault }

// Evaluate implements [build.Pkg].
func (m *KernelOutOfTreeModulesPkg) Evaluate(ctx build.BuildContext) error {
	if m.Kernel == nil {
		return fmt.Errorf("linux: KernelOutOfTreeModulesPkg has no KernelPkg")
	}
	if m.Source == nil {
		return fmt.Errorf("linux: KernelOutOfTreeModulesPkg has no source package")
	}
	k := m.Kernel
	if k.Target != "" && (k.CrossCC == nil || k.CrossBinUtils == nil) {
		return fmt.Errorf("linux: Target is %q but CrossCC/CrossBinUtils are not set", k.Target)
	}

	k.installBuildDeps(ctx)
	kernelSrc, err := ctx.InputPkg(k.Source, "source")
	if err != nil {
		return err
	}
	obj, err := ctx.WritableInputPkg(k, "linux")
	if err != nil {
		return err
	}
	moduleSrc, err := ctx.WritableInputPkg(m.Source, "module")
	if err != nil {
		return err
	}
	k.setupEnv(ctx)
	makeArgs := []string{"make", "-C", kernelSrc, "O=" + obj, "ARCH=" + k.arch()}
	if k.Target != "" {
		makeArgs = append(makeArgs, "CROSS_COMPILE="+k.Target+"-")
	}
	if k.LLVM {
		makeArgs = append(makeArgs, "LLVM=1", "LLVM_IAS=1")
	}
	makeArgs = append(makeArgs, k.MakeArgs...)

	if err := ctx.Run("make-modules", slices.Concat(makeArgs, []string{"M=" + moduleSrc, "modules"})...); err != nil {
		return fmt.Errorf("linux: build out-of-tree modules: %w", err)
	}
	installArgs := []string{"M=" + moduleSrc, "INSTALL_MOD_PATH=" + filepath.Join(ctx.Output(), "usr")}
	if m.InstallModDir != "" {
		installArgs = append(installArgs, "INSTALL_MOD_DIR="+m.InstallModDir)
	}
	installArgs = append(installArgs, "modules_install")
	if err := ctx.Run("make-install", slices.Concat(makeArgs, installArgs)...); err != nil {
		return fmt.Errorf("linux: install out-of-tree modules: %w", err)
	}
	return nil
}

var _ build.Pkg = (*KernelOutOfTreeModulesPkg)(nil)
