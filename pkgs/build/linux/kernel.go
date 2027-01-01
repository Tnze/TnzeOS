package linux

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Tnze/TnzeOS/build"
)

// KernelPkg builds the Linux kernel core (vmlinux) and keeps the prepared
// object tree in its output. The boot image and loadable modules are built by
// the separate packages returned by [KernelPkg.Image], [KernelPkg.Modules]
// and [KernelPkg.OutOfTreeModules].
//
// The package supports native and cross builds. For a native build leave
// Target, CrossCC and CrossBinUtils empty; the kernel is built with the host
// compiler found on PATH, which the common base bundle provides. For a cross
// build set Target to the GNU triplet and fill CrossCC and CrossBinUtils with
// the target compiler and binutils.
type KernelPkg struct {
	Source build.Pkg
	Base   build.Pkg

	// Flex and BC generate the Kconfig parser and the time conversion
	// constants. The released source tarball already ships the generated
	// kconfig parser, but timeconst.h is produced at build time from
	// kernel/time/timeconst.bc by bc.
	Flex build.Pkg
	BC   build.Pkg

	// CrossCC and CrossBinUtils are the target compiler and binutils used when
	// Target is set. The host tools come from the common base bundle.
	CrossCC       build.Pkg
	CrossBinUtils build.Pkg

	// Arch is the kernel architecture name, for example "x86", "arm64" or
	// "riscv". It defaults to the host architecture.
	Arch string
	// Target is the GNU triplet of the target kernel for cross builds. Empty
	// means a native build.
	Target string

	// Defconfig is the configuration target, for example "defconfig",
	// "x86_64_defconfig" or "tinyconfig". A name that does not end in
	// "config" gets "_defconfig" appended, so "x86_64" and
	// "x86_64_defconfig" are equivalent. It defaults to "defconfig" when
	// ConfigFile is empty. Defconfig and ConfigFile are mutually exclusive.
	Defconfig string
	// ConfigFile is a path relative to the target directory pointing to a
	// complete .config file. The file is copied into the kernel object tree
	// and normalized with olddefconfig before the build. It is mutually
	// exclusive with Defconfig.
	ConfigFile string
	// ConfigOptions are extra Kconfig lines appended to the selected
	// configuration before olddefconfig, for example "CONFIG_KERNEL_XZ=y" or
	// "# CONFIG_MODULES is not set".
	ConfigOptions []string

	// MakeArgs are extra arguments appended to every make invocation, for
	// example "LOCALVERSION=-tnze".
	MakeArgs []string
	// LLVM builds the kernel with clang and the LLVM tools by passing LLVM=1
	// and LLVM_IAS=1 to make. The clang toolchain must be available in the
	// build environment, for example through Base.
	LLVM bool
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
	if k.Defconfig != "" && k.ConfigFile != "" {
		return fmt.Errorf("linux: Defconfig and ConfigFile are mutually exclusive")
	}

	configOptions, err := k.configOptions()
	if err != nil {
		return err
	}

	k.installBuildDeps(ctx)

	src, err := ctx.InputPkg(k.Source, "source")
	if err != nil {
		return err
	}
	k.setupEnv(ctx)

	obj := filepath.Join(ctx.WorkDir(), "linux")
	configPath := filepath.Join(obj, ".config")
	makeArgs := []string{"make", "-C", src, "O=" + obj, "ARCH=" + k.arch()}
	if k.Target != "" {
		makeArgs = append(makeArgs, "CROSS_COMPILE="+k.Target+"-")
	}
	if k.LLVM {
		makeArgs = append(makeArgs, "LLVM=1", "LLVM_IAS=1")
	}
	makeArgs = append(makeArgs, k.MakeArgs...)

	if k.ConfigFile != "" {
		inputConfig, err := ctx.InputFile(k.ConfigFile, "kernel.config")
		if err != nil {
			return fmt.Errorf("linux: config file %q: %w", k.ConfigFile, err)
		}
		if err := ctx.Run("configure", "install", "-D", "-m", "0644", inputConfig, configPath); err != nil {
			return fmt.Errorf("linux: configure: %w", err)
		}
	} else if err := ctx.Run("configure", slices.Concat(makeArgs, []string{normalizeDefconfig(k.Defconfig)})...); err != nil {
		return fmt.Errorf("linux: configure: %w", err)
	}

	if len(configOptions) > 0 {
		optionsPath, err := ctx.InputString(strings.Join(configOptions, "\n")+"\n", "kernel.config.options")
		if err != nil {
			return fmt.Errorf("linux: config options: %w", err)
		}
		mergeScript := filepath.Join(src, "scripts", "kconfig", "merge_config.sh")
		if err := ctx.Run("configure-options", "sh", mergeScript, "-m", "-O", obj, configPath, optionsPath); err != nil {
			return fmt.Errorf("linux: apply config options: %w", err)
		}
	}
	if k.ConfigFile != "" || len(configOptions) > 0 {
		if err := ctx.Run("olddefconfig", slices.Concat(makeArgs, []string{"olddefconfig"})...); err != nil {
			return fmt.Errorf("linux: olddefconfig: %w", err)
		}
	}

	if err := ctx.Run("make", slices.Concat(makeArgs, []string{"vmlinux"})...); err != nil {
		return fmt.Errorf("linux: build kernel: %w", err)
	}
	if err := ctx.Run("modules-prepare", slices.Concat(makeArgs, []string{"modules_prepare"})...); err != nil {
		return fmt.Errorf("linux: prepare modules: %w", err)
	}
	// External module builds resolve kernel symbols through Module.symvers.
	// The vmlinux build produces vmlinux.symvers for all built-in exports.
	if err := ctx.Run("install-symvers", "cp",
		filepath.Join(obj, "vmlinux.symvers"),
		filepath.Join(obj, "Module.symvers"),
	); err != nil {
		return fmt.Errorf("linux: install Module.symvers: %w", err)
	}
	// Keep the complete kernel object tree in the output so [KernelPkg.Image],
	// [KernelPkg.Modules] and [KernelPkg.OutOfTreeModules] can mount it as their
	// build tree input.
	if err := ctx.Run("install-build-tree", "cp", "-a", obj+"/.", ctx.Output()); err != nil {
		return fmt.Errorf("linux: install build tree: %w", err)
	}
	return nil
}

func (k *KernelPkg) installBuildDeps(ctx build.BuildContext) {
	ctx.InstallBuild(k.Base)
	ctx.InstallBuild(k.Flex)
	ctx.InstallBuild(k.BC)
	if k.CrossCC != nil {
		ctx.InstallBuild(k.CrossCC)
	}
	if k.CrossBinUtils != nil {
		ctx.InstallBuild(k.CrossBinUtils)
	}
}

func (k *KernelPkg) setupEnv(ctx build.BuildContext) {
	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	ctx.SetEnv("MAKEFLAGS", "--jobserver-auth=fifo:"+ctx.JobServer())
	// The binutils linker is configured with --with-sysroot=/sysroot, so it
	// does not search /usr/lib for indirect shared library dependencies of
	// host tools (for example libelf's zlib/zstd/lzma/bz2 dependencies).
	ctx.SetEnv("HOSTLDFLAGS", "-Wl,-rpath-link=/usr/lib")
}

func (k *KernelPkg) arch() string {
	return ArchName(k.Arch)
}

func (k *KernelPkg) configOptions() ([]string, error) {
	options := make([]string, 0, len(k.ConfigOptions))
	for _, line := range k.ConfigOptions {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if strings.ContainsAny(line, "\r\n") {
			return nil, fmt.Errorf("linux: config option %q must be a single line", line)
		}
		if !strings.HasPrefix(line, "#") && !strings.Contains(line, "=") {
			return nil, fmt.Errorf("linux: invalid config option %q: want CONFIG_NAME=value or a comment", line)
		}
		options = append(options, line)
	}
	return options, nil
}

func normalizeDefconfig(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return "defconfig"
	}
	if strings.HasSuffix(name, "config") {
		return name
	}
	return name + "_defconfig"
}

var _ build.Pkg = (*KernelPkg)(nil)
