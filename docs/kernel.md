# Linux kernel

`pkgs/build/linux` 提供以下软件包：

- `linux.KernelPkg`：构建内核本体 `vmlinux` 和完整的 kernel objtree，支持
  native 和 cross 构建。
- `linux.KernelImagePkg`（通过 `KernelPkg.Image()` 获取）：从 `KernelPkg` 的
  objtree 构建并安装启动镜像。
- `linux.KernelModulesPkg`（通过 `KernelPkg.Modules()` 获取）：从 `KernelPkg`
  的 objtree 构建并安装可加载模块。
- `linux.KernelOutOfTreeModulesPkg`（通过 `KernelPkg.OutOfTreeModules(source)`
  获取）：基于 `KernelPkg` 的 objtree 编译和安装树外模块，`source` 是一个输出
  模块源码树的 `build.Pkg`。
- `linux.HeaderPkg`：构建用户态内核头文件（`linux-headers`），供 glibc 等
  软件包使用。

`KernelImagePkg`、`KernelModulesPkg` 和 `KernelOutOfTreeModulesPkg` 是同级包，
都通过 `InputPkg` 使用 `KernelPkg` 的输出。

`linux.FromSource(hostPkgs, sourceManager, linux.KernelOptions{...})` 获取内核源码，
并从 `hostPkgs` 解析内核构建所需的全部依赖与工具链：`bash`、`coreutils`、
`diffutils`、`findutils`、`util-linux`、`gawk`、`grep`、`sed`、`make`、`bison`、
`m4`、`flex`、`bc`、`perl`、`python`、`pkgconf`、`zlib`、`openssl`、`elfutils`、
`tar`、`gzip`、`xz`、`bzip2` 以及编译器。调用方只需要填写 `KernelOptions`，不需要手动
构造 `KernelPkg` 或逐个填写依赖字段。

## 输出布局

`KernelPkg` 的输出是完整的 kernel objtree（包含 `.config`、`vmlinux`、
`System.map`、`Module.symvers` 和生成的头文件等），供镜像和模块包作为 Input
使用。其中 `Module.symvers` 由 `vmlinux.symvers` 复制而来，用于树外模块构建。

`KernelImagePkg` 的输出：

```
boot/bzImage        # 或其他架构的 Image / zImage
boot/System.map
boot/config
```

`boot/<image>` 的文件名和 make target 由架构决定：x86 为 `bzImage`，arm64/riscv 为
`Image`，arm 为 `zImage`。

`KernelModulesPkg` 的输出：

```
usr/lib/modules/<release>/
```

安装模块后，`modules_install` 创建的 `<release>/build` 和 `<release>/source`
符号链接会被删除，因为它们指向构建期的 kernel objtree。

`KernelOutOfTreeModulesPkg` 的输出：

```
usr/lib/modules/<release>/<INSTALL_MOD_DIR>/
```

`INSTALL_MOD_DIR` 默认由内核决定（`updates`），可通过
`KernelOutOfTreeModulesPkg.InstallModDir` 覆盖。

## 关键选项

| 字段 | 说明 |
|------|------|
| `Arch` | 内核架构名，例如 `x86`、`arm64`、`riscv`。默认为宿主架构。 |
| `Target` | 交叉编译时的 GNU triplet，同时用作 `CROSS_COMPILE` 前缀。留空表示本地编译；GNU 交叉构建时 `FromSource` 会根据工具链的目标三元组自动填写。 |
| `HostCC` / `CC` | GNU 构建使用的宿主编译器和目标编译器；`LLVM` 构建只需要 `CC`，且必须是 Clang 工具链。通常由 `FromSource` 自动选择。 |
| `BinUtils` | GNU 构建使用的目标 binutils；`LLVM` 构建使用 Clang 工具链内的 LLVM 工具，不需要该字段。 |
| `Defconfig` | 配置名称或 make 目标，例如 `x86_64`、`x86_64_defconfig`、`defconfig`、`tinyconfig`。不以 `config` 结尾的名称会自动补上 `_defconfig`。为空且未设置 `ConfigFile` 时默认 `defconfig`。 |
| `ConfigFile` | 可选：相对于 `${TARGET}` 的完整 `.config` 文件路径。与 `Defconfig` 互斥；设置后会复制到 objtree 并运行 `olddefconfig`。 |
| `ConfigOptions` | 可选：追加到配置中的 Kconfig 行列表，例如 `CONFIG_KERNEL_XZ=y`、`# CONFIG_MODULES is not set`。设置后会运行 `olddefconfig` 规范化配置。 |
| `MakeArgs` | 传给每次 make 调用的额外参数，例如 `LOCALVERSION=-tnze`。 |
| `LLVM` | 为 true 时向 make 传入 `LLVM=1 LLVM_IAS=1`，使用 `CC` 提供的 Clang 工具链构建内核和主机工具。 |
| `PkgName` | 输出路径中使用的包名，默认 `linux`。 |
| `Flex` / `BC` | 生成 Kconfig 解析器和时间转换常量所需的 `flex` 和 `bc`。内核源码 tarball 不包含 Kconfig 生成的解析器，也不包含 `include/generated/timeconst.h`，因此构建环境需要它们。 |

## 配置方式

使用 defconfig 名称：

```go
kernel, err := linux.FromSource(hostPkgs, sourceManager, linux.KernelOptions{
    Arch:      "x86",
    Defconfig: "x86_64", // 等价于 x86_64_defconfig
})
```

使用完整配置文件（路径相对于 `${TARGET}`）：

```go
kernel, err := linux.FromSource(hostPkgs, sourceManager, linux.KernelOptions{
    Arch:       "arm64",
    ConfigFile: "configs/my-kernel.config",
})
```

在任一配置基础上追加 Kconfig 选项：

```go
kernel, err := linux.FromSource(hostPkgs, sourceManager, linux.KernelOptions{
    Arch:      "x86",
    Defconfig: "x86_64_defconfig",
    ConfigOptions: []string{
        "CONFIG_KERNEL_XZ=y",
        "# CONFIG_MODULES is not set",
    },
})
```

追加选项后会执行 `make olddefconfig`，由内核 Kconfig 自动处理依赖和新增符号。

## 构建镜像和模块

```go
kernel, err := linux.FromSource(hostPkgs, sourceManager, linux.KernelOptions{
    Arch:      "x86",
    Defconfig: "x86_64_defconfig",
})

image := kernel.Image()
modules := kernel.Modules()
outOfTreeModules := kernel.OutOfTreeModules(moduleSourcePkg)
outOfTreeModules.InstallModDir = "extra" // 可选，默认 updates
```

镜像格式按架构固定：x86 使用 `bzImage`，arm64/riscv 使用 `Image`，arm 使用
`zImage`。

## 内核头文件

`linux.HeaderPkg` 用内核源码构建 `usr` 目录下的头文件并安装。它声明
`bash`、`gawk`、`grep`、`sed`、`binutils`、`coreutils`、`diffutils`、
`findutils`、`rsync`、`make` 和编译器为构建依赖；`Arch` 决定安装哪套架构的
头文件（写入包的 `Config`，参与哈希）。

`linux.ArchName(arch)` 把 Go 架构名和常见别名映射为内核架构名（例如
`amd64` → `x86`、`arm64` → `arm64`、`riscv64` → `riscv`），空字符串映射为
宿主架构。

## 需要的源码包

`linux-headers` 和内核都从 `${TARGET}/dl` 读取内核源码 tarball，例如
`linux-7.3.1.tar.xz`。`flex`、`bc` 的 tarball（`flex-2.6.4.tar.lz`、
`bc-1.08.2.tar.gz`）同样放在 `${TARGET}/dl`，由使用它们的构建流程获取。

x86_64 内核构建会启用 objtool，它需要 `libelf`（由 `elfutils` 提供）；内核的
生成脚本需要 `perl` 和 `python`；`linux.FromSource` 会从 `hostPkgs` 自动解析这些
工具。