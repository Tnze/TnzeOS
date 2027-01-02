package linux

import (
	"errors"
	"fmt"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/build/source"
	"github.com/Tnze/TnzeOS/pkgs/build/gnu"
)

// KernelPkg builds the Linux kernel core (vmlinux) and keeps the prepared
// object tree in its output. The boot image and loadable modules are built by
// the separate packages returned by [KernelPkg.Image], [KernelPkg.Modules]
// and [KernelPkg.OutOfTreeModules].
//
// Use [FromSource] to fetch the kernel source and resolve all build
// dependencies. The package supports native and cross builds: a GNU build
// uses HostCC for host tools, CC for the kernel and BinUtils for the target
// tools; an LLVM build uses the Clang toolchain in CC for both host and
// target code.
type KernelPkg struct {
	Source build.Pkg

	// Host build tools used by Kbuild and its scripts.
	Bash      build.Pkg
	CoreUtils build.Pkg
	DiffUtils build.Pkg
	FindUtils build.Pkg
	UtilLinux build.Pkg

	GAwk build.Pkg
	Grep build.Pkg
	Sed  build.Pkg

	Make  build.Pkg
	Bison build.Pkg
	M4    build.Pkg
	// Flex and BC generate the Kconfig parser, the DTC lexer/parser and the
	// time conversion constants.
	Flex build.Pkg
	BC   build.Pkg

	// Perl and Python run kernel build scripts and code generators.
	Perl   build.Pkg
	Python build.Pkg
	// Pkgconf is invoked by Kbuild as HOSTPKG_CONFIG.
	Pkgconf build.Pkg

	// ZLib, XZ and BZip2 provide the shared libraries that host tools such as
	// objtool's libelf dependency link against. OpenSSL signs kernel modules,
	// and Elfutils provides libelf for objtool.
	ZLib     build.Pkg
	OpenSSL  build.Pkg
	Elfutils build.Pkg

	// Tar, GZip, XZ and BZip2 compress kernel images and modules.
	Tar   build.Pkg
	GZip  build.Pkg
	XZ    build.Pkg
	BZip2 build.Pkg

	// HostCC compiles the host tools Kbuild builds and runs during the build.
	// LLVM builds use Clang for host tools as well and leave it empty.
	HostCC build.Toolchain
	// CC compiles the kernel itself. For LLVM builds it must be a Clang
	// toolchain; for GNU builds it is the (cross) GCC toolchain.
	CC build.Toolchain
	// BinUtils provides the target assembler, linker and binutils for GNU
	// builds. LLVM builds use the tools from the Clang toolchain instead.
	BinUtils build.BinUtilsPkg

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
	// and LLVM_IAS=1 to make. CC must provide a Clang toolchain.
	LLVM bool
	// PkgName overrides the package name used in the output path. It defaults
	// to "linux".
	PkgName string
}

// KernelOptions configures the kernel package returned by [FromSource].
type KernelOptions struct {
	Arch          string
	Target        string
	Defconfig     string
	ConfigFile    string
	ConfigOptions []string
	MakeArgs      []string
	LLVM          bool
	PkgName       string
}

// FromSource fetches the Linux source tree and resolves the kernel package
// together with all of its build dependencies from hostPkgs.
func FromSource(hostPkgs build.PkgProvider, sourceManager *source.SourceManager, opts KernelOptions) (*KernelPkg, error) {
	source, err := sourceManager.Fetch("linux")
	if err != nil {
		return nil, fmt.Errorf("failed to fetch source code for linux: %w", err)
	}

	pkg := &KernelPkg{
		Source:        source,
		Arch:          opts.Arch,
		Target:        opts.Target,
		Defconfig:     opts.Defconfig,
		ConfigFile:    opts.ConfigFile,
		ConfigOptions: slices.Clone(opts.ConfigOptions),
		MakeArgs:      slices.Clone(opts.MakeArgs),
		LLVM:          opts.LLVM,
		PkgName:       opts.PkgName,
	}

	if err := errors.Join(
		build.Assign(&pkg.Bash, hostPkgs, "bash"),
		build.Assign(&pkg.CoreUtils, hostPkgs, "coreutils"),
		build.Assign(&pkg.DiffUtils, hostPkgs, "diffutils"),
		build.Assign(&pkg.FindUtils, hostPkgs, "findutils"),
		build.Assign(&pkg.UtilLinux, hostPkgs, "util-linux"),
		build.Assign(&pkg.GAwk, hostPkgs, "gawk"),
		build.Assign(&pkg.Grep, hostPkgs, "grep"),
		build.Assign(&pkg.Sed, hostPkgs, "sed"),
		build.Assign(&pkg.Make, hostPkgs, "make"),
		build.Assign(&pkg.Bison, hostPkgs, "bison"),
		build.Assign(&pkg.M4, hostPkgs, "m4"),
		build.Assign(&pkg.Flex, hostPkgs, "flex"),
		build.Assign(&pkg.BC, hostPkgs, "bc"),
		build.Assign(&pkg.Perl, hostPkgs, "perl"),
		build.Assign(&pkg.Python, hostPkgs, "python"),
		build.Assign(&pkg.Pkgconf, hostPkgs, "pkgconf"),
		build.Assign(&pkg.ZLib, hostPkgs, "zlib"),
		build.Assign(&pkg.OpenSSL, hostPkgs, "openssl"),
		build.Assign(&pkg.Elfutils, hostPkgs, "elfutils"),
		build.Assign(&pkg.Tar, hostPkgs, "tar"),
		build.Assign(&pkg.GZip, hostPkgs, "gzip"),
		build.Assign(&pkg.XZ, hostPkgs, "xz"),
		build.Assign(&pkg.BZip2, hostPkgs, "bzip2"),
	); err != nil {
		return nil, fmt.Errorf("failed to fill dependencies for linux: %w", err)
	}

	target := opts.Target
	if target == "" {
		target = gnu.TargetTriplet(opts.Arch)
	}
	if opts.LLVM {
		if err := build.SelectToolchain(&pkg.CC, hostPkgs, target); err != nil {
			return nil, fmt.Errorf("failed to select clang toolchain for linux: %w", err)
		}
	} else {
		hostTriplet := gnu.TargetTriplet(runtime.GOARCH)
		if err := errors.Join(
			build.SelectToolchain(&pkg.HostCC, hostPkgs, hostTriplet),
			build.SelectToolchain(&pkg.CC, hostPkgs, target),
			build.SelectBinUtils(&pkg.BinUtils, hostPkgs, target),
		); err != nil {
			return nil, fmt.Errorf("failed to select toolchain for linux: %w", err)
		}
		if pkg.Target == "" && pkg.CC.Triple != pkg.HostCC.Triple {
			pkg.Target = pkg.CC.Triple
		}
	}
	if err := pkg.validate(); err != nil {
		return nil, err
	}
	return pkg, nil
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
	if err := k.validate(); err != nil {
		return err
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
	makeArgs := k.makeArgs(src, obj)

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

func (k *KernelPkg) validate() error {
	if k.CC.ToolchainBundle == nil {
		return fmt.Errorf("linux: KernelPkg has no CC toolchain")
	}
	if k.LLVM && !isClangToolchain(k.CC) {
		return fmt.Errorf("linux: LLVM build requires a clang toolchain, got %q", k.CC.CC)
	}
	if !k.LLVM {
		if k.HostCC.ToolchainBundle == nil {
			return fmt.Errorf("linux: KernelPkg has no HostCC toolchain")
		}
		if k.BinUtils == nil {
			return fmt.Errorf("linux: KernelPkg has no BinUtils")
		}
		if isClangToolchain(k.CC) {
			return fmt.Errorf("linux: clang toolchain %q requires LLVM builds", k.CC.CC)
		}
	}
	return nil
}

func isClangToolchain(tc build.Toolchain) bool {
	return strings.Contains(filepath.Base(tc.CC), "clang")
}

func (k *KernelPkg) makeArgs(src, obj string) []string {
	args := []string{"make", "-C", src, "O=" + obj, "ARCH=" + k.arch()}
	if k.Target != "" {
		args = append(args, "CROSS_COMPILE="+k.Target+"-")
	}
	if k.LLVM {
		args = append(args, "LLVM=1", "LLVM_IAS=1")
	}
	return append(args, k.MakeArgs...)
}

func (k *KernelPkg) installBuildDeps(ctx build.BuildContext) {
	for _, pkg := range [...]build.Pkg{
		k.Bash,
		k.CoreUtils,
		k.DiffUtils,
		k.FindUtils,
		k.UtilLinux,
		k.GAwk,
		k.Grep,
		k.Sed,
		k.Make,
		k.Bison,
		k.M4,
		k.Flex,
		k.BC,
		k.Perl,
		k.Python,
		k.Pkgconf,
		k.ZLib,
		k.OpenSSL,
		k.Elfutils,
		k.Tar,
		k.GZip,
		k.XZ,
		k.BZip2,
	} {
		if pkg != nil {
			ctx.InstallBuild(pkg)
		}
	}
	if k.HostCC.ToolchainBundle != nil {
		ctx.InstallBuild(k.HostCC)
	}
	if k.CC.ToolchainBundle != nil {
		ctx.InstallBuild(k.CC)
	}
	if k.BinUtils != nil {
		ctx.InstallBuild(k.BinUtils)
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
