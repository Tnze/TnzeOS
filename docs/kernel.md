# Linux kernel

`pkgs/linux.KernelPkg` builds a Linux kernel image and, optionally, its loadable
modules. It supports native and cross builds.

## 输出布局

构建结果安装到包的输出目录：

```
boot/bzImage        # 或其他架构的 Image / zImage
boot/System.map
boot/config
lib/modules/<release>/
```

`boot/<image>` 的文件名取自 `ImagePath`。模块默认会构建并安装，可以用
`NoModules` 关闭。

## 关键选项

| 字段 | 说明 |
|------|------|
| `Arch` | 内核架构名，例如 `x86`、`arm64`、`riscv`。默认为宿主架构。 |
| `Target` | 交叉编译时的 GNU triplet。留空表示本地编译。 |
| `CrossCC` / `CrossBinUtils` | 交叉编译器的目标编译器和 binutils；设置 `Target` 时必须填写。 |
| `Defconfig` | 配置目标，例如 `defconfig`、`x86_64_defconfig`、`tinyconfig`。默认 `defconfig`。 |
| `Image` / `ImagePath` | 生成内核镜像的 make 目标和镜像在 objtree 中的相对路径。按 `Arch` 提供默认值。 |
| `MakeArgs` | 传给每次 make 调用的额外参数，例如 `LOCALVERSION=-tnze`。 |
| `NoModules` | 跳过模块的构建和安装。 |

内核源码 tarball 不包含 Kconfig 生成的解析器，也不包含
`include/generated/timeconst.h`，因此构建环境需要 `flex`、`bison` 和 `bc`。
`cmd/linuxkernel` 会用 prebuilt 编译器先从源码构建 `flex` 和 `bc`，再构建内核。

预定义 bundle 位于 `./bundles`，可执行入口位于 `./cmd`。

运行前需要把以下源码 tarball 放到 `${TARGET}/dl`：

```
linux-7.3.1.tar.xz
flex-2.6.4.tar.lz
bc-1.08.2.tar.gz
```

## 测试 bundle

```sh
# 快速冒烟测试：默认使用 tinyconfig，不构建模块
go run ./cmd/linuxkernel

# 构建模块
go run ./cmd/linuxkernel -modules

# 使用完整一点的配置
go run ./cmd/linuxkernel -config defconfig
```

可用参数：

- `-target`：target 目录，默认 `target`。
- `-j`：并行构建数。
- `-arch`：内核架构名，默认 `x86`。
- `-config`：配置目标，默认 `tinyconfig`。
- `-modules`：构建并安装模块。

`tinyconfig` 只用于验证构建流程能跑通，生成的镜像不包含完整驱动，通常不能
直接启动。`defconfig` 更接近真实配置，但 x86_64 的默认配置会启用 objtool，
它需要 `libelf` 开发文件；当前 prebuilt 集合中没有这个包，需要先补充。
