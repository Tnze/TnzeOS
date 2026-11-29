package linux

import (
	"fmt"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/pkgs/source"
)

// KernelPkg builds a Linux kernel image and, unless NoModules is set, its
// loadable modules.
//
// The package supports native and cross builds. For a native build leave
// Target, CrossCC and CrossBinUtils empty; the kernel is built with the host
// compiler from HostCC. For a cross build set Target to the GNU triplet and
// fill CrossCC and CrossBinUtils with the target compiler and binutils.
type KernelPkg struct {
	Source *source.SourcePkg `dep-type:"input"`

	Shell     build.Pkg `dep-type:"build" dep-name:"bash|sh"`
	CoreUtils build.Pkg `dep-type:"build" dep-name:"coreutils"`
	Sed       build.Pkg `dep-type:"build" dep-name:"sed"`
	Grep      build.Pkg `dep-type:"build" dep-name:"grep"`
	Awk       build.Pkg `dep-type:"build" dep-name:"gawk|awk"`
	M4        build.Pkg `dep-type:"build" dep-name:"m4"`
	DiffUtils build.Pkg `dep-type:"build" dep-name:"diffutils"`
	FindUtils build.Pkg `dep-type:"build" dep-name:"findutils"`
	Tar       build.Pkg `dep-type:"build" dep-name:"tar"`
	// GZip compresses the kernel image on arches whose image target is
	// compressed, such as x86's bzImage.
	GZip build.Pkg `dep-type:"build" dep-name:"gzip"`
	// XZ is used when the kernel is configured with CONFIG_KERNEL_XZ.
	XZ    build.Pkg `dep-type:"build" dep-name:"xz"`
	Bison build.Pkg `dep-type:"build" dep-name:"bison"`
	// Flex and BC generate the Kconfig parser and the time conversion
	// constants. The kernel source tarball does not ship those generated files.
	Flex build.Pkg `dep-type:"build" dep-name:"flex"`
	BC   build.Pkg `dep-type:"build" dep-name:"bc"`
	Perl build.Pkg `dep-type:"build" dep-name:"perl"`

	Make build.Pkg `dep-type:"build" dep-name:"make"`

	// HostCC and HostBinUtils build the kernel's host-side helpers. In a native
	// build they also compile and link the kernel itself.
	HostCC       build.Pkg `dep-type:"build" dep-name:"gcc|cc"`
	HostBinUtils build.Pkg `dep-type:"build" dep-name:"binutils"`

	// CrossCC and CrossBinUtils are the target compiler and binutils used when
	// Target is set. The kernel still uses HostCC/HostBinUtils for its helpers.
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
	// Name overrides the package name used in the output path. It defaults to
	// "linux".
	Name string
}

// Descriptor implements [build.Pkg].
func (k *KernelPkg) Descriptor() *build.PkgDesc {
	name := k.Name
	if name == "" {
		name = "linux"
	}
	desc := build.Descriptor(name, k.Source.Version, build.CategoryDefault, k)
	desc.Config = strings.Join([]string{
		k.arch(),
		k.Target,
		k.defconfig(),
		k.image(),
		k.imagePath(),
		strings.Join(k.MakeArgs, " "),
		fmt.Sprint(k.NoModules),
	}, "\x00")
	return desc
}

// Evaluate implements [build.Pkg].
func (k *KernelPkg) Evaluate(ctx build.BuildContext) error {
	if k.Target != "" && (k.CrossCC == nil || k.CrossBinUtils == nil) {
		return fmt.Errorf("linux: Target is %q but CrossCC/CrossBinUtils are not set", k.Target)
	}
	if k.imagePath() == "" {
		return fmt.Errorf("linux: no default image path for arch %q; set ImagePath", k.arch())
	}

	src, err := k.Source.Input(ctx)
	if err != nil {
		return err
	}
	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	ctx.SetEnv("LD_LIBRARY_PATH", "/usr/lib64:/usr/lib")
	ctx.SetEnv("MAKEFLAGS", "--jobserver-auth=fifo:"+ctx.JobServer())

	obj := filepath.Join("/build", "linux")
	args := []string{"-C", src, "O=" + obj, "ARCH=" + k.arch()}
	if k.Target != "" {
		args = append(args, "CROSS_COMPILE="+k.Target+"-")
	}
	args = append(args, k.MakeArgs...)

	if err := ctx.Run(append(append([]string{"make"}, args...), k.defconfig())...); err != nil {
		return fmt.Errorf("linux: configure: %w", err)
	}
	if err := ctx.Run(append(append([]string{"make"}, args...), k.image())...); err != nil {
		return fmt.Errorf("linux: build image: %w", err)
	}

	if !k.NoModules {
		if err := ctx.Run(append(append([]string{"make"}, args...), "modules")...); err != nil {
			return fmt.Errorf("linux: build modules: %w", err)
		}
		install := append(append([]string{"make"}, args...),
			"INSTALL_MOD_PATH="+ctx.Output(),
			"modules_install",
		)
		if err := ctx.Run(install...); err != nil {
			return fmt.Errorf("linux: install modules: %w", err)
		}
		// modules_install links <release>/build and <release>/source back to the
		// object tree, which is removed after the build. Drop those links.
		script := "rm -f " +
			filepath.Join(ctx.Output(), "lib", "modules") + "/*/build " +
			filepath.Join(ctx.Output(), "lib", "modules") + "/*/source"
		if err := ctx.Run("bash", "-c", script); err != nil {
			return fmt.Errorf("linux: clean module links: %w", err)
		}
	}

	boot := filepath.Join(ctx.Output(), "boot")
	if err := ctx.Run("mkdir", "-p", boot); err != nil {
		return err
	}
	if err := ctx.Run("cp",
		filepath.Join(obj, k.imagePath()),
		filepath.Join(boot, filepath.Base(k.imagePath())),
	); err != nil {
		return fmt.Errorf("linux: install image: %w", err)
	}
	for _, file := range []string{"System.map", ".config"} {
		if err := ctx.Run("cp",
			filepath.Join(obj, file),
			filepath.Join(boot, strings.TrimPrefix(file, ".")),
		); err != nil {
			return fmt.Errorf("linux: install %s: %w", file, err)
		}
	}
	return nil
}

func (k *KernelPkg) arch() string {
	if k.Arch != "" {
		return k.Arch
	}
	switch runtime.GOARCH {
	case "amd64", "386":
		return "x86"
	case "arm64":
		return "arm64"
	case "riscv64":
		return "riscv"
	case "arm":
		return "arm"
	default:
		return runtime.GOARCH
	}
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
