package linux

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/Tnze/TnzeOS/build"
)

// KernelPkg builds a Linux kernel image and, unless NoModules is set, its
// loadable modules.
//
// The package supports native and cross builds. For a native build leave
// Target, CrossCC and CrossBinUtils empty; the kernel is built with the host
// compiler found on PATH, which the common base bundle provides. For a cross
// build set Target to the GNU triplet and fill CrossCC and CrossBinUtils with
// the target compiler and binutils.
type KernelPkg struct {
	Source build.Pkg `dep-type:"input"`
	Base   build.Pkg `dep-type:"build" dep-name:"base"`

	// Flex and BC generate the Kconfig parser and the time conversion
	// constants. The released source tarball already ships the generated
	// kconfig parser, but timeconst.h is produced at build time from
	// kernel/time/timeconst.bc by bc.
	Flex build.Pkg `dep-type:"build" dep-name:"flex"`
	BC   build.Pkg `dep-type:"build" dep-name:"bc"`

	// CrossCC and CrossBinUtils are the target compiler and binutils used when
	// Target is set. The host tools come from the common base bundle.
	CrossCC       build.Pkg `dep-type:"build"`
	CrossBinUtils build.Pkg `dep-type:"build"`

	// Arch is the kernel architecture name, for example "x86", "arm64" or
	// "riscv". It defaults to the host architecture.
	Arch string
	// Target is the GNU triplet of the target kernel for cross builds. Empty
	// means a native build.
	Target string
	// Defconfig is the configuration target, for example "defconfig",
	// "x86_64_defconfig" or "tinyconfig". It defaults to "defconfig".
	Defconfig string
	// Image is the make target that produces the kernel image. It defaults to
	// "bzImage" on x86, "Image" on arm64/riscv and "zImage" on arm.
	Image string
	// ImagePath is the image path relative to the kernel object tree. It
	// defaults to the standard location for Arch.
	ImagePath string
	// MakeArgs are extra arguments appended to every make invocation, for
	// example "LOCALVERSION=-tnze".
	MakeArgs []string
	// NoModules disables building and installing loadable modules.
	NoModules bool
	// PkgName overrides the package name used in the output path. It defaults
	// to "linux".
	PkgName string
}

// Name implements [build.Pkg].
func (k *KernelPkg) Name() string {
	if k.PkgName != "" {
		return k.PkgName
	}
	return "linux"
}

// Version implements [build.Pkg].
func (k *KernelPkg) Version() string { return k.Source.Version() }

// Category implements [build.Pkg].
func (k *KernelPkg) Category() build.PkgCategory { return build.CategoryDefault }

// Evaluate implements [build.Pkg].
func (k *KernelPkg) Evaluate(ctx build.BuildContext) error {
	if k.Target != "" && (k.CrossCC == nil || k.CrossBinUtils == nil) {
		return fmt.Errorf("linux: Target is %q but CrossCC/CrossBinUtils are not set", k.Target)
	}
	if k.imagePath() == "" {
		return fmt.Errorf("linux: no default image path for arch %q; set ImagePath", k.arch())
	}

	ctx.InstallBuild(k.Base)
	ctx.InstallBuild(k.Flex)
	ctx.InstallBuild(k.BC)
	if k.CrossCC != nil {
		ctx.InstallBuild(k.CrossCC)
	}
	if k.CrossBinUtils != nil {
		ctx.InstallBuild(k.CrossBinUtils)
	}

	src, err := ctx.InputPkg(k.Source, "source")
	if err != nil {
		return err
	}
	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	ctx.SetEnv("MAKEFLAGS", "--jobserver-auth=fifo:"+ctx.JobServer())

	obj := filepath.Join("/build", "linux")
	args := []string{"-C", src, "O=" + obj, "ARCH=" + k.arch()}
	if k.Target != "" {
		args = append(args, "CROSS_COMPILE="+k.Target+"-")
	}
	args = append(args, k.MakeArgs...)

	if err := ctx.Run("configure", append(append([]string{"make"}, args...), k.defconfig())...); err != nil {
		return fmt.Errorf("linux: configure: %w", err)
	}
	if err := ctx.Run("make", append(append([]string{"make"}, args...), k.image())...); err != nil {
		return fmt.Errorf("linux: build image: %w", err)
	}

	if !k.NoModules {
		if err := ctx.Run("make-modules", append(append([]string{"make"}, args...), "modules")...); err != nil {
			return fmt.Errorf("linux: build modules: %w", err)
		}
		install := append(append([]string{"make"}, args...),
			"INSTALL_MOD_PATH="+ctx.Output(),
			"modules_install",
		)
		if err := ctx.Run("make-install", install...); err != nil {
			return fmt.Errorf("linux: install modules: %w", err)
		}
		// modules_install links <release>/build and <release>/source back to the
		// object tree, which is removed after the build. Drop those links.
		script := "rm -f " +
			filepath.Join(ctx.Output(), "lib", "modules") + "/*/build " +
			filepath.Join(ctx.Output(), "lib", "modules") + "/*/source"
		if err := ctx.Run("clean-module-links", "bash", "-c", script); err != nil {
			return fmt.Errorf("linux: clean module links: %w", err)
		}
	}

	boot := filepath.Join(ctx.Output(), "boot")
	if err := ctx.Run("mkdir", "mkdir", "-p", boot); err != nil {
		return err
	}
	if err := ctx.Run("install-image", "cp",
		filepath.Join(obj, k.imagePath()),
		filepath.Join(boot, filepath.Base(k.imagePath())),
	); err != nil {
		return fmt.Errorf("linux: install image: %w", err)
	}
	for _, file := range []string{"System.map", ".config"} {
		if err := ctx.Run("install-"+strings.TrimPrefix(file, "."), "cp",
			filepath.Join(obj, file),
			filepath.Join(boot, strings.TrimPrefix(file, ".")),
		); err != nil {
			return fmt.Errorf("linux: install %s: %w", file, err)
		}
	}
	return nil
}

func (k *KernelPkg) arch() string {
	return ArchName(k.Arch)
}

func (k *KernelPkg) defconfig() string {
	if k.Defconfig != "" {
		return k.Defconfig
	}
	return "defconfig"
}

func (k *KernelPkg) image() string {
	if k.Image != "" {
		return k.Image
	}
	switch k.arch() {
	case "x86":
		return "bzImage"
	case "arm64", "riscv":
		return "Image"
	case "arm":
		return "zImage"
	default:
		return "all"
	}
}

func (k *KernelPkg) imagePath() string {
	if k.ImagePath != "" {
		return k.ImagePath
	}
	switch k.arch() {
	case "x86":
		return filepath.Join("arch", "x86", "boot", "bzImage")
	case "arm64":
		return filepath.Join("arch", "arm64", "boot", "Image")
	case "riscv":
		return filepath.Join("arch", "riscv", "boot", "Image")
	case "arm":
		return filepath.Join("arch", "arm", "boot", "zImage")
	default:
		return ""
	}
}

var _ build.Pkg = (*KernelPkg)(nil)
