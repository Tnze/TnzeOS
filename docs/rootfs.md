# Rootfs

`cmd/rootfs` 构建一个可直接启动的 Linux rootfs，默认目标是 `aarch64-linux-gnu`
+ glibc + s6，并在构建完成后把目录树打包成 tar 或 erofs 镜像。

```sh
# 默认：aarch64-linux-gnu、glibc、s6，输出 tar.gz
go run ./cmd/rootfs

# 输出未压缩 tar
go run ./cmd/rootfs -format tar

# 输出 erofs（需要构建机安装 erofs-utils）
go run ./cmd/rootfs -format erofs
```

## 参数

| 参数 | 默认值 | 说明 |
|------|--------|------|
| `-target` | `target` | 构建目录，prebuilts、源码和输出都在这里。 |
| `-j` | CPU 数 | 并行构建任务数。 |
| `-triplet` | `aarch64-linux-gnu` | 目标 GNU triplet。 |
| `-arch` | `arm64` | 安装内核头文件时使用的内核架构名。 |
| `-build` | `x86_64-pc-linux-gnu` | 构建机的 GNU triplet。 |
| `-libc` | `glibc` | 目标 libc，可选 `glibc` 或 `musl`。 |
| `-init` | `s6` | init 系统。目前只实现 `s6`。 |
| `-format` | `tar.gz` | 打包格式：`tar`、`tar.gz` 或 `erofs`。 |

## 构建流程

`cmd/rootfs` 使用 [bundles/base](../bundles/base/base.go) 创建目标构建环境：

```
binutils (cross) -> linux headers -> gcc-initial -> glibc (cross) -> gcc
```

然后交叉编译 rootfs 中的软件包：

- `glibc`：C 库和动态加载器。
- `bash`：`/bin/sh` 和登录 shell。
- `coreutils`：基础用户态工具。
- `skalibs`、`execline`、`s6`、`s6-linux-init`：s6 进程监督体系。
- `util-linux`：只构建 rootfs 需要的 `mount`、`umount` 和 `agetty`。

所有软件包都用同一套工具链构建，结果缓存在 `${TARGET}/out`，重复运行不会重建
已经存在的包。

`bash`、`coreutils` 和 `util-linux` 在交叉构建时还会编译运行在构建机上的辅助
程序，因此它们通过 `BuildCC` 显式依赖 prebuilt host gcc。公共 base bundle 不
包含 host 编译器，避免把约 1.8G 的工具链放进每个目标包的挂载层。

## 基础环境包

基础环境文件（`/etc`、s6 配置、`/sbin/init` 等）以 Go 源码形式预写在
`cmd/rootfs/base.go` 中，每个文件都带有自己的权限位。它们由
`bundles/rootfs.Pkg` 打包成 tar 归档，在构建容器内以
`--no-same-owner --preserve-permissions` 解压到包输出。这样权限位、符号链接和
FIFO 都由 tar 原样恢复，不依赖构建机能否设置这些位。

基础环境本身是一个普通的 `build.Pkg`。rootfs 由 `bundle.Bundle` 合并以下成员：

glibc、bash、coreutils、skalibs、execline、s6、s6-linux-init、util-linux、
rootfs-base。

`rootfs-base` 放在最后，因此基础环境的 `/etc` 和入口点会覆盖软件包安装的同名
文件。需要替换基础环境时：

- 用 `rootfsOptions.Base` 传入自定义的 `*rootfs.Base`；
- 或用 `rootfsOptions.BaseFiles` 传入一个完整的 `build.Pkg`。

## rootfs 布局

构建结果是一个普通目录 `target/out/rootfs-1.0.0-<hash>/`：

```
/bin -> usr/bin
/sbin -> usr/sbin
/lib -> usr/lib
/etc/s6-linux-init/current/   # s6-linux-init 配置
/etc/s6-linux-init/skel/      # s6-linux-init 安装的脚本模板
/usr/bin/console-shell        # agetty 直接启动的 root shell
/usr/sbin/init                # /sbin/init
/usr/bin/s6-svscan            # pid 1
/dev /proc /sys /run /tmp     # 启动时挂载的目录
```

`/sbin/init` 是 s6-linux-init 的 stage 1 脚本。它挂载 devtmpfs 和 `/run`
tmpfs，把 `run-image` 复制到 `/run`，然后执行 `s6-svscan`：

1. `s6-svscan` 作为 pid 1 启动 run-image 中的 logger、shutdownd 和 runleveld
   服务。
2. 然后运行 `scripts/rc.init`。`rc.init` 挂载 `/proc`、`/sys` 和 `/tmp`，
   为存在的串口/虚拟控制台创建 getty 服务，最后用 `s6-svscanctl -a` 启动它们。
3. agetty 使用 `console-shell` 直接启动 root 登录 shell，不经过 login/PAM，
   因此镜像默认无密码。

`halt`、`poweroff`、`reboot`、`shutdown` 和 `telinit` 位于 `/sbin`，和 sysvinit
的接口兼容。

## 输出

归档写在 `${TARGET}/images/`：

```
rootfs-aarch64-linux-gnu-glibc-s6.tar.gz
rootfs-aarch64-linux-gnu-glibc-s6.tar      # -format tar
rootfs-aarch64-linux-gnu-glibc-s6.erofs    # -format erofs
```

tar 归档中的条目直接以 `/` 为根，不包含顶层目录，可以直接解压到目标分区。
归档会把所有文件 uid/gid 规范为 `root`，并固定时间戳，方便复现构建。

### erofs

`-format erofs` 依赖构建机上的 `mkfs.erofs`（erofs-utils）。它不属于 prebuilt
host 工具集，需要自行安装。如果镜像里的文件需要归 root 所有，`mkfs.erofs`
需要支持 `--all-root`。

## 需要的源码包

所有源码包都从 `${TARGET}/dl` 读取：

```
binutils-2.47.tar.lz
gcc-16.2.0.tar.xz
glibc-2.44.tar.xz
linux-7.3.1.tar.xz
rsync-3.5.2.tar.gz
bash-5.3.tar.gz
coreutils-9.12.tar.xz
util-linux-2.42.4.tar.xz
skalibs-2.16.0.0.tar.gz
execline-2.10.0.0.tar.gz
s6-2.15.1.1.tar.gz
s6-linux-init-1.2.0.2.tar.gz
```
