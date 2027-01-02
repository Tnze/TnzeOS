# Raspberry Pi Zero W 系统构建计划

目标是构建一套能在 Raspberry Pi Zero W（BCM2835、ARM1176JZF-S、ARMv6、
512 MiB RAM）上启动的 TnzeOS 系统。先按底向上的顺序补齐基础模块，最后再在
设备上联调和查漏补缺。

本文只记录 Zero W 的板级启动链、包清单与实施进度；通用的系统镜像分层与打包
设计见 [system-image.md](system-image.md)，多板型 profile 与统一镜像设计见
[rpi.md](rpi.md)。

## 启动链与产物

Raspberry Pi 的 GPU 固件流程为：

1. GPU 从 SD 卡第一分区读取 `bootcode.bin`；
2. `bootcode.bin` 加载 `start.elf`（及 `fixup.dat`）；
3. `start.elf` 读取 `config.txt`、`cmdline.txt`、设备树、内核和 initramfs；
4. 内核运行 initramfs 的 `/init`，挂载第二分区上的 EROFS rootfs 并切换根；
5. 进入 `s6-linux-init` / `s6` 管理用户态服务。

因此需要两个镜像：

- **启动分区（FAT）**：`bootcode.bin`、`start.elf`、`fixup.dat`、
  `config.txt`、`cmdline.txt`、内核镜像、`bcm2835-rpi-zero-w.dtb`、
  `initramfs.cpio.gz`。
- **rootfs（EROFS）**：glibc 或 musl、s6 全家桶（`skalibs`、`execline`、
  `s6`、`s6-linux-init`）、基础命令行工具和 `/etc` 下的系统配置。

后续如需直接烧录 SD 卡，可以在两个镜像之上再加一个带分区表的整盘镜像；
当前先分别产出两个独立镜像。

## 分层计划

### 1. 主机工具与镜像基础

- [x] `pkgs/build/gnu/cpio`：GNU cpio，用于生成 cpio 格式 initramfs。
- [x] `pkgs/build/gnu/mtools`：提供 `mcopy` 等工具，直接写 FAT 镜像，无需挂载。
- [x] `pkgs/build/dosfstools`：提供 `mkfs.fat`。
- [x] `images.FATImagePkg`：把一组包的内容打成 FAT32 镜像。
- [x] `images.InitramfsPkg`：把一组包的内容打成 `initramfs.cpio*`，支持
  gzip、bzip2、xz、lzma、zstd、lzip 和不压缩，默认 gzip。
- [x] `pkgs/build/linux.KernelDTBsPkg`（`KernelPkg.DTBs()`）：构建并安装内核设备树。

### 2. 板级启动文件

- [x] `pkgs/bundles/rpi.BootFilesPkg`：与板型无关的启动分区组装包，从
  `raspi-firmware` 源码包拷贝固件文件，并组合板型配置给出的内核镜像、DTB、
  initramfs 和 `config.txt` / `cmdline.txt`，产出启动分区目录树。
- [ ] 用 `images.NewFATImage` 把 `BootFilesPkg` 包装成最终的 FAT 启动分区。

### 3. ARMv6 目标工具链与内核

- [ ] 为 Raspberry Pi Zero W 准备 ARMv6 工具链。目标包使用
  `pkgs/build/llvm.ClangPkg` 构建的带 ARM backend 的 clang 编译（包括 glibc）；
  同时通过 `pkgs/build/gnu/gcc.CrossFromSource` 复用 bootstrap 的交叉工具链
  流程（交叉 binutils → gcc-initial → glibc-initial → 交叉 GCC），
  configure 时指定 `--with-arch=armv6 --with-fpu=vfp --with-float=hard`，
  把最终交叉 GCC 产出的 target `libgcc` / `libstdc++` 作为 clang 工具链的
  `RuntimeDeps` 并安装进根文件系统。glibc-initial 只用于构建交叉 GCC，
  最终 rootfs 中的 glibc 仍由 clang 构建。
  内核目前可以直接走 clang 路径：`KernelPkg{Arch: "arm", LLVM: true}`，
  Kbuild 在 `LLVM=1 ARCH=arm` 下会自动加上 `--target=arm-linux-gnueabi`，
  并按 `bcm2835_defconfig` 的 `CONFIG_CPU_ARM1176` 使用 `-march=armv6k -msoft-float`，
  不需要 `CROSS_COMPILE`。
- [ ] 用 `bcm2835_defconfig` 构建内核。主线内核已经支持 BCM2835 / ARM1176
  以及 `bcm2835-rpi-zero-w.dtb`，已启用 MMC_BCM2835、PL011 串口等基础驱动，
  不需要移植驱动。
- [ ] 补充根文件系统所需的内核配置：
  - `CONFIG_MISC_FILESYSTEMS=y`
  - `CONFIG_EROFS_FS=y`
  （`bcm2835_defconfig` 默认关闭了 `MISC_FILESYSTEMS`，只开 `EROFS_FS` 不会生效。）
- [ ] 构建并安装内核模块（`KernelPkg.Modules()`）。
- [ ] 生成设备树（`KernelPkg.DTBs()`）并确认包含
  `dtbs/bcm2835-rpi-zero-w.dtb`。
- [ ] Clang backend 需要包含 ARM：使用 `cmd/linuxkernel -arch arm` 时
  `pkgs/build/llvm` 会自动把 `LLVM_TARGETS_TO_BUILD` 设为 `X86;ARM`，因此首次
  需要重新编译 clang。

### 4. initramfs 与根文件系统

- [ ] 编写最小 initramfs `/init`：挂载 `/proc`、`/sys`、`/dev`，等待
  root 分区，挂载 EROFS，`switch_root` 到 rootfs 的 `/sbin/init`。
- [ ] 用 `images.NewInitramfs` 打包 initramfs（可先用静态链接的 BusyBox 或一个
  极小的静态 C 程序作为 `/init`）。
- [ ] 组装 rootfs：glibc、`libgcc`、`libstdc++` 与 `s6`、`s6-linux-init`、
  `s6-rc`、`execline`、`skalibs`，以及基础工具（coreutils、bash 等）。
- [ ] 使用 `s6-linux-init-maker` 生成 `/etc/s6-linux-init/current` 和
  `/sbin/init`，并准备首批服务（getty、mount、日志等）。
- [ ] 用 `images.NewEroFSImage` 把 rootfs 打成 EROFS 镜像。

### 5. 板级装配与验证

- [ ] `pkgs/bundles/rpi` 提供完整的 Zero W 包集合，组装启动分区与 rootfs。
- [ ] `cmd/rpi` 作为构建入口，输出 FAT 和 EROFS 两个镜像。
- [ ] 在设备上验证启动，记录串口日志并补齐缺失驱动、配置和服务。

## 当前已落地的基础模块说明

- `images.NewFATImage(hostPkgs, pkgs...)`：把 `pkgs` 挂载/合并到 `/sysroot`，
  创建 `output.vfat.img`（默认 64M FAT32，卷标 `BOOT`），再用 `mcopy` 把
  `/sysroot` 下的文件复制到镜像根目录。
- `images.NewInitramfs(hostPkgs, compression, pkgs...)`：把 `pkgs` 合并到
  `/sysroot`，通过 `find | cpio --format=newc` 生成压缩或未压缩的
  initramfs，输出文件名根据压缩格式为 `initramfs.cpio.gz`、`.bz2`、
  `.xz`、`.lzma`、`.zst`、`.lz` 或 `.cpio`。Linux 内核 initramfs
  支持 gzip、bzip2、lzma、xz、zstd；lzip 仅保留输出能力，不用于内核引导。
- `KernelPkg.DTBs()`：在 kernel objtree 上执行 `dtbs` 和 `dtbs_install`，
  输出到 `dtbs/` 子目录。
- `rpi.BootFilesPkg`：通用的启动文件组装包。Zero W 由 `armhf` 变体覆盖：
  从 `raspi-firmware` 源码包拷贝固件文件，将内核 `zImage` 安装为
  `kernel.img`，安装 `bcm2835-rpi-zero-w.dtb` 与启动配置。
  `rpi.FromSource(prebuilts, sourceManager, variant)` 接受变体参数；
  `cmd/rpi` 通过 `-variant` 选择 `armhf` 或 `arm64`（默认 `armhf`）。

## 已知待确认项

1. 内核 clang 路径需要实际跑一次 `-arch arm -defconfig bcm2835_defconfig`
   验证 ARM backend、`zImage` 和 DTB 产物；用户态（s6/glibc）使用 clang
   构建，交叉 GCC 只用于提供 target 运行时（libgcc/libstdc++）。
2. `config.txt` 中的 `device_tree` / `initramfs` 指令与固件版本相关，上机
   验证时确认。
3. initramfs `/init` 的实现方式（静态 BusyBox 或独立静态程序）待定。
4. rootfs 是否需要只读根上的可写 overlay/tmpfs，以及持久化数据放哪里。
5. WiFi 固件和无线网络工具暂不纳入第一版最小系统。
