package linux

import (
	"fmt"
	"path/filepath"
	"slices"

	"github.com/Tnze/TnzeOS/build"
)

// KernelDTBsPkg builds and installs the device trees for a kernel built by
// Kernel. It is a sibling of [KernelImagePkg] and [KernelModulesPkg].
type KernelDTBsPkg struct {
	Kernel *KernelPkg
}

// DTBs returns a package that builds and installs the kernel device trees.
func (k *KernelPkg) DTBs() *KernelDTBsPkg {
	return &KernelDTBsPkg{Kernel: k}
}

// Name implements [build.Pkg].
func (m *KernelDTBsPkg) Name() string { return m.Kernel.Name() + "-dtbs" }

// Version implements [build.Pkg].
func (m *KernelDTBsPkg) Version() string { return m.Kernel.Version() }

// Category implements [build.Pkg].
func (m *KernelDTBsPkg) Category() build.PkgCategory { return build.CategoryDefault }

// Evaluate implements [build.Pkg].
func (m *KernelDTBsPkg) Evaluate(ctx build.BuildContext) error {
	if m.Kernel == nil {
		return fmt.Errorf("linux: KernelDTBsPkg has no KernelPkg")
	}
	k := m.Kernel
	if err := k.validate(); err != nil {
		return err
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
	makeArgs := k.makeArgs(src, obj)

	if err := ctx.Run("make-dtbs", slices.Concat(makeArgs, []string{"dtbs"})...); err != nil {
		return fmt.Errorf("linux: build dtbs: %w", err)
	}
	installPath := filepath.Join(ctx.Output(), "dtbs")
	if err := ctx.Run("install-dtbs", slices.Concat(makeArgs, []string{"INSTALL_DTBS_PATH=" + installPath, "dtbs_install"})...); err != nil {
		return fmt.Errorf("linux: install dtbs: %w", err)
	}
	return nil
}

var _ build.Pkg = (*KernelDTBsPkg)(nil)
