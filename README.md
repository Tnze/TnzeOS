# TnzeOS

TnzeOS 是一个嵌入式 Linux 系统解决方案。借鉴 Nix 的声明式配置与可复现构建理念，代替 Buildroot、Yocto 等传统工具，将声明式配置与可复现构建引入嵌入式开发领域。

## 快速开始

目前可用的是 bootstrap 流程，它使用已有的 prebuilt host 工具从源码重建同一套工具，并打包成新的 prebuilt 归档：

```sh
# 先准备 ${TARGET}/prebuilts 下的初始 prebuilt 集合，并把源码 tarball 放入 ${TARGET}/dl
go run ./cmd/bootstrap

# 指定目标架构
go run ./cmd/bootstrap -arch aarch64

# 在 x86_64 上交叉生成 aarch64 的 prebuilt 集
#（Canadian cross，build 机器架构自动从 prebuilt 推断）
mkdir -p target-aarch64 && cp -a target/prebuilts target-aarch64/
go run ./cmd/bootstrap -arch aarch64 -target target-aarch64
```

构建产物是 `${TARGET}/out/bootstrap-1.0.0-<hash>/bootstrap.tar.gz`，解压到
`${TARGET}/prebuilts` 后即可作为下一轮 bootstrap 的初始环境。

更多设计细节见 [DESIGN.md](DESIGN.md)，bootstrap 流程见
[docs/bootstrap.md](docs/bootstrap.md)，构建沙箱见
[docs/building-enviroment.md](docs/building-enviroment.md)，构建模型见
[docs/build-model.md](docs/build-model.md)，rootfs 过滤与 strip 见
[docs/rootfs-strip.md](docs/rootfs-strip.md)，许可证管理与 SBOM 见
[docs/licensing-sbom.md](docs/licensing-sbom.md)，Raspberry Pi 镜像变体与统一镜像见
[docs/rpi.md](docs/rpi.md)，Zero W 系统构建计划见
[docs/rpi-zero-w.md](docs/rpi-zero-w.md)。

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