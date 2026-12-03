# TnzeOS

TnzeOS 是一个嵌入式 Linux 系统解决方案。借鉴 Nix 的声明式配置与可复现构建理念，代替 Buildroot、Yocto 等传统工具，将声明式配置与可复现构建引入嵌入式开发领域。

## 快速开始

目前可用的是 bootstrap 流程，它使用已有的 prebuilt host 工具从源码重建同一套工具，并打包成新的 prebuilt 归档：

```sh
# 先准备 ${TARGET}/prebuilts 下的初始 prebuilt 集合
go run ./cmd/bootstrap

# 指定 host 架构
go run ./cmd/bootstrap -arch aarch64

# 在 x86_64 上交叉生成 aarch64 的 prebuilt 集
#（Canadian cross，自动识别，不需要 qemu）
mkdir -p target-aarch64 && cp -a target/prebuilts target-aarch64/
go run ./cmd/bootstrap -arch aarch64 -target target-aarch64
```

内核可以在同一套 prebuilt 工具链上单独构建：

```sh
go run ./cmd/linuxkernel
```

构建 aarch64 的 glibc + s6 rootfs，并打包成 tar 或 erofs：

```sh
go run ./cmd/rootfs                 # 默认 tar.gz
go run ./cmd/rootfs -format erofs   # 需要 erofs-utils
```

更多设计细节见 [DESIGN.md](DESIGN.md)，内核构建见 [docs/kernel.md](docs/kernel.md)，
rootfs 构建见 [docs/rootfs.md](docs/rootfs.md)，其他文档见 [docs/](docs/)。

## 系统组成部分

### Images

取决于项目需要，你可以决定让 TnzeOS 只负责构建 rootfs，也可以让 TnzeOS 直接构建出最终的磁盘镜像。

可用的选项有：

- 构建完整 GPT 镜像： GPT(EFI System Partition(Bootloader + Microcode + Kernel + InitRamFS) + RootFS)
- 仅构建 RootFS 镜像，剩余打包工作由其他自定义工具完成

### Rootfs

Rootfs 为系统提供基本的执行环境，包含所需基础软件包。

可用的组合如下：

- Systemd 全家桶：glibc + systemd
- BusyBox 全家桶：glibc/musl + BusyBox Init
- S6 系统：glibc/musl + s6 + s6-rc
- Dinit 系统：glibc/musl + Dinit
