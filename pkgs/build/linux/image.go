package linux

import (
	"fmt"
	"path/filepath"
	"slices"

	"github.com/Tnze/TnzeOS/build"
)

// KernelImagePkg builds and installs a boot image from the kernel object tree
// produced by Kernel. It is a sibling of [KernelModulesPkg].
type KernelImagePkg struct {
	Kernel *KernelPkg
}

// Image returns a package that builds and installs a boot image for this
// kernel.
func (k *KernelPkg) Image() *KernelImagePkg {
	return &KernelImagePkg{Kernel: k}
}

// Name implements [build.Pkg].
func (m *KernelImagePkg) Name() string { return m.Kernel.Name() + "-image" }

// Version implements [build.Pkg].
func (m *KernelImagePkg) Version() string { return m.Kernel.Version() }

// Category implements [build.Pkg].
func (m *KernelImagePkg) Category() build.PkgCategory { return build.CategoryDefault }

// Evaluate implements [build.Pkg].
func (m *KernelImagePkg) Evaluate(ctx build.BuildContext) error {
	if m.Kernel == nil {
		return fmt.Errorf("linux: KernelImagePkg has no KernelPkg")
	}
	k := m.Kernel
	if k.Target != "" && (k.CrossCC == nil || k.CrossBinUtils == nil) {
		return fmt.Errorf("linux: Target is %q but CrossCC/CrossBinUtils are not set", k.Target)
	}
	imageTarget, imagePath, err := defaultImage(k.arch())
	if err != nil {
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
	makeArgs := []string{"make", "-C", src, "O=" + obj, "ARCH=" + k.arch()}
	if k.Target != "" {
		makeArgs = append(makeArgs, "CROSS_COMPILE="+k.Target+"-")
	}
	if k.LLVM {
		makeArgs = append(makeArgs, "LLVM=1", "LLVM_IAS=1")
	}
	makeArgs = append(makeArgs, k.MakeArgs...)
	if err := ctx.Run("make", slices.Concat(makeArgs, []string{imageTarget})...); err != nil {
		return fmt.Errorf("linux: build image: %w", err)
	}

	boot := filepath.Join(ctx.Output(), "boot")
	if err := ctx.Run("mkdir", "mkdir", "-p", boot); err != nil {
		return err
	}
	if err := ctx.Run("install-image", "cp",
		filepath.Join(obj, imagePath),
		filepath.Join(boot, filepath.Base(imagePath)),
	); err != nil {
		return fmt.Errorf("linux: install image: %w", err)
	}
	if err := ctx.Run("install-System.map", "cp",
		filepath.Join(obj, "System.map"),
		filepath.Join(boot, "System.map"),
	); err != nil {
		return fmt.Errorf("linux: install System.map: %w", err)
	}
	if err := ctx.Run("install-config", "cp",
		filepath.Join(obj, ".config"),
		filepath.Join(boot, "config"),
	); err != nil {
		return fmt.Errorf("linux: install config: %w", err)
	}
	return nil
}

func defaultImage(arch string) (target, path string, err error) {
	switch arch {
	case "x86":
		return "bzImage", filepath.Join("arch", "x86", "boot", "bzImage"), nil
	case "arm64", "riscv":
		return "Image", filepath.Join("arch", arch, "boot", "Image"), nil
	case "arm":
		return "zImage", filepath.Join("arch", "arm", "boot", "zImage"), nil
	default:
		return "", "", fmt.Errorf("linux: no default image target for arch %q", arch)
	}
}

var _ build.Pkg = (*KernelImagePkg)(nil)
