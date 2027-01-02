# Raspberry Pi 镜像

`pkgs/bundles/rpi` 提供 `armhf` 与 `arm64` 两种镜像变体，构建命令通过
`-variant` 选择：

```sh
# 默认：统一 32 位镜像，覆盖 Pi 1/Zero/Zero W、Pi 2、Pi 3、Pi 4、Zero 2 W
go run ./cmd/rpi -variant armhf

# 统一 64 位镜像：Pi 3、Pi 4、Pi 5、Zero 2 W
go run ./cmd/rpi -variant arm64
```

| 变体 | 目标三元组 | 覆盖型号 | 内核配置 | 产物前缀 |
|---|---|---|---|---|
| `armhf` | `arm-linux-gnueabihf`（ARMv6 基线） | Pi 1、Zero、Zero W、Pi 2、Pi 3、Pi 4、Zero 2 W（32 位模式） | `bcm2835_defconfig` + `multi_v7_defconfig` | `rpi-armhf-*` |
| `arm64` | `aarch64-linux-gnu` | Pi 3、Pi 4、Pi 5、Zero 2 W | arm64 `defconfig` | `rpi-arm64-*` |

`rpi.FromSource(prebuilts, sourceManager, variant)` 解析对应变体的完整包图，
`variant` 为 `rpi.VariantARMHF` 或 `rpi.VariantARM64`。

## 模块划分

- `variants.go`：两种变体的目标三元组、GCC 参数、固件文件、DTB 列表与启动配置。
- `bootfiles.go`：与变体无关的 `BootFilesPkg`。它接收固件文件列表、任意源文件
  到启动分区路径的映射（内核镜像、DTB）、initramfs 和配置文本。
- `hostpkgs.go`：定义只运行在构建机上的 HostPkgs，包括 Clang、交叉 binutils、
  交叉 GCC 工具链以及工具链 bootstrap 所用的内核头文件。
- `targetpkgs.go`：只构造目标侧包（内核、固件、initramfs、启动文件目录树、
  libc、libgcc/libstdcxx、s6init），需要工具链时直接从 `hostPkgs` 取。
  `armhf` 与 `arm64` 的内核列表直接在 `NewTargetPkgs` 中分支构造。
- `bundle.go`：把选定变体的全部内核模块、libc、libgcc/libstdc++ 和 s6init
  组装成 EROFS rootfs，把 `BootFilesPkg` 组装成 FAT 启动分区。
- `cmd/rpi`：通过 `-variant` 选择变体，输出启动分区镜像与 rootfs 镜像。

`TargetPkgs.Kernels` 保存每个内核配置对应的 `linux.KernelPkg`、镜像、DTB 和
模块包；`arm64` 单内核时同时保留 `Kernel` / `KernelImage` / `KernelDTBs` /
`KernelModules` 作为别名。

## 统一镜像的兼容性设计

### `armhf`

- rootfs 用户态以 ARMv6 + VFPv2 硬浮点基线构建，ARMv6 指令是 ARMv7/ARMv8
  32 位模式的子集，因此 Pi 1/Zero 到 Pi 4 都可以运行同一套用户态。
- Linux 无法用同一个 ARM 内核同时支持非 SMP 的 ARMv6 BCM2835 与 SMP 的
  ARMv7 BCM283x/BCM2711 SoC，因此启动分区携带两个内核：
  - `kernel.img`：`bcm2835_defconfig`，供 Pi 1 / Zero / Zero W 固件使用；
  - `kernel7.img` 与 `kernel7l.img`：`multi_v7_defconfig`，分别供 32 位
    Pi 2/3 和 32 位 Pi 4 固件使用。
- 启动分区同时放入各代固件文件和两套内核的 DTB，`config.txt` 不设置
  `device_tree=`，由固件按板型自动选择匹配的 DTB。

### `arm64`

- arm64 `defconfig` 同时支持 BCM2837、BCM2711 和 BCM2712。
- 同一份 `Image` 同时安装为 `kernel8.img`（Pi 3/4 固件选择）和
  `kernel_2712.img`（Pi 5 固件选择），启动分区带上全部 64 位 DTB。
- `config.txt` 设置 `arm_64bit=1`。

### 为什么没有覆盖所有型号的单一 rootfs

Pi 1 / Zero 只能执行 ARMv6 32 位代码，而 Pi 5 只支持 64 位内核；两者无法
共享同一套用户态二进制。因此提供 `armhf` 与 `arm64` 两个统一镜像：`armhf`
覆盖全部 32 位可运行的型号，`arm64` 覆盖全部 64 位型号。每个变体的启动分区
都已包含多代固件与 DTB。
