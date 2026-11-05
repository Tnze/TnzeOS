# TnzeOS

TnzeOS 是一个嵌入式 Linux 系统解决方案。基于 Nix 基础设施，代替 Buildroot、Yocto 等传统工具，将声明式配置与可复现构建引入嵌入式开发领域。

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
