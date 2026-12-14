# Linux kernel

`pkgs/linux` 提供两个软件包：

- `linux.KernelPkg`：构建 Linux 内核镜像，以及（默认）可加载模块。支持
  native 和 cross 构建。
- `linux.HeaderPkg`：构建用户态内核头文件（`linux-headers`），供 glibc 等
  软件包使用。

目前没有单独的内核构建命令，这两个包由其他代码按需创建（例如 bootstrap
流程使用 `linux.HeaderPkg`）。

## 内核输出布局

构建结果安装到包的输出目录：

```
boot/bzImage        # 或其他架构的 Image / zImage
boot/System.map
boot/config
lib/modules/<release>/
```

`boot/<image>` 的文件名取自 `ImagePath`。模块默认会构建并安装，可以用
`NoModules` 关闭。安装模块后，`modules_install` 创建的 `<release>/build` 和
`<release>/source` 符号链接会被删除，因为它们指向构建后已被清理的对象树。

## 关键选项

| 字段 | 说明 |
|------|------|
| `Arch` | 内核架构名，例如 `x86`、`arm64`、`riscv`。默认为宿主架构。 |
| `Target` | 交叉编译时的 GNU triplet，同时用作 `CROSS_COMPILE` 前缀。留空表示本地编译。 |
| `CrossCC` / `CrossBinUtils` | 交叉编译器的目标编译器和 binutils；设置 `Target` 时必须填写。 |
| `Defconfig` | 配置目标，例如 `defconfig`、`x86_64_defconfig`、`tinyconfig`。默认 `defconfig`。 |
| `Image` / `ImagePath` | 生成内核镜像的 make 目标和镜像在 objtree 中的相对路径。按 `Arch` 提供默认值：x86 默认 `bzImage`，arm64/riscv 默认 `Image`，arm 默认 `zImage`。 |
| `MakeArgs` | 传给每次 make 调用的额外参数，例如 `LOCALVERSION=-tnze`。 |
| `NoModules` | 跳过模块的构建和安装。 |
| `Name` | 输出路径中使用的包名，默认 `linux`。 |
| `Flex` / `BC` | 生成 Kconfig 解析器和时间转换常量所需的 `flex` 和 `bc`。内核源码 tarball 不包含 Kconfig 生成的解析器，也不包含 `include/generated/timeconst.h`，因此构建环境需要它们。 |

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