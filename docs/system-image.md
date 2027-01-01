# 系统镜像构建

本文记录从零构建一个可启动的 TnzeOS 系统镜像的通用分层与打包设计，不针对任何
具体开发板。板级启动链、内核配置、分区内容和进度记录在各自的板级文档中（例如
[rpi-zero-w.md](rpi-zero-w.md)），本文只定义所有板卡共用的构建模型。

## 目标

- 镜像的构建输入只有 **prebuilt bootstrap + source bundle**：
  - prebuilt bootstrap（`pkgs/bundles/bootstrap` 的 `FromPrebuilts`）提供初始的宿主机
    工具环境；
  - 其余宿主机工具、目标工具链、目标系统软件包和镜像本身全部由源码包编译得到。
- prebuilt bootstrap 只作为构建工具，不作为目标系统内容的来源；目标系统内容一律
  面向目标架构从源码构建。
- 最终提交给 executor 的根目标是一个或多个镜像包，所有中间包都是依赖图上的普通
  节点，由 executor 按完整身份缓存和调度。

## 关键决策

### 1. HostPkgs 与 TargetPkgs 是定义期的包集合

构建在 Go 代码中分为两个包集合，二者都实现 `build.PkgProvider`：

- **HostPkgs**：在构建机上运行的工具。由 prebuilt bootstrap 的包与从源码编译的
  宿主工具（例如 cmake、ninja、带目标架构 backend 的 clang、pkgconf、perl、
  镜像打包工具等）组成。
- **TargetPkgs**：面向目标系统的包。可执行代码按目标 CPU 架构/三元组编译；目标
  libc、内核、内核模块、用户态工具，以及启动配置、initramfs、启动文件目录树等
  目标侧内容包也归入这个集合。

这两个集合**只是代码组织和依赖解析的结构，不是依赖图中的聚合节点**：

- 集合本身没有对应的"集合元包"参与构建；
- 每个 Target 包在 `Evaluate` 里只 `InstallBuild` 它实际用到的具体 Host 包，
  只 `InstallSysroot` 它实际用到的具体 Target 包；
- 因此不存在"HostPkgs 全部构建完成才能开始编译 Target 包"的全局门槛，构建顺序
  和并行度完全由细粒度依赖图决定。

集合之间的依赖方向是单向的：Target 包可以依赖 Host 包（构建工具）和 Target 包
（目标 sysroot/运行时）；Host 包只依赖 prebuilt bootstrap 和其他 Host 包，不依赖
Target 包。这样两个集合之间不会形成依赖环。

Toolchain（交叉编译器及其 binutils 等）虽然产出目标架构代码，但运行在构建机上，
属于 HostPkgs。构建 TargetPkgs 时从 HostPkgs 中按目标三元组选择工具链和具体工具。

### 2. 依赖语义沿用 build-model

HostPkgs 与 TargetPkgs 不引入新的依赖角色，沿用 [build-model.md](build-model.md)：

- `InstallBuild`：构建期宿主工具，进入构建根 `/`；不构成产物的运行时依赖。
- `InstallSysroot`：目标包，进入目标 `/sysroot`，同时是当前包的运行时依赖。
- `InputPkg` 等输入：只保证先构建并显式挂载，不自动进入 `/` 或 `/sysroot`。

因此镜像包合并选中的 Target 包时，只会带入它们的运行时闭包，构建这些包所用的
宿主工具不会进入镜像。

### 3. 镜像包显式选取 TargetPkgs 成员

- 分区镜像由普通包生成：`images.FATImagePkg` 生成 FAT 引导分区镜像，
  `images.EroFSImagePkg` 生成 EROFS 根文件系统镜像。它们与普通包一样输出到
  `${TARGET}/out/...`。
- 镜像内容由板级定义从 TargetPkgs 中**显式选取**后传给镜像包，不存在"打包全部
  TargetPkgs 成员"的隐式规则。每个分区只包含自己需要的包，避免构建期内容或另一
  个分区的内容混入。
- 镜像制作工具（`mkfs.fat`、`mcopy`、`mkfs.erofs` 等）来自 HostPkgs，通过
  `InstallBuild` 进入镜像包的构建环境；被合并的目标包通过 `InstallSysroot`
  进入 `/sysroot`，再由镜像包按分区格式打包。
- 板级组装包（如启动文件目录树、initramfs）是 TargetPkgs 的普通成员；镜像包只负责
  把选中的包合并成文件系统镜像，不关心文件的具体来源。

### 4. Executor 支持一次提交多个根目标

`BubbleWrapExecutor.Build` 的目标参数改为可变参数，把一组根目标放在同一次构建
会话中：

- 所有根目标共享同一个 resolver、文件哈希缓存、构建缓存、JobServer 和 target
  目录锁；
- 公共依赖只构建一次；
- 任一目标失败即取消整个会话，全部目标成功才返回成功。

镜像包之间互相独立，不需要谁依赖谁，也不需要为了让两个镜像一起构建而造一个仅
用于聚合的假包。引导分区镜像和 rootfs 镜像作为两个根目标一次提交，由共享的依赖
图保证公共目标包只构建一次。既有单目标调用按"只传一个目标"继续工作。

### 5. 板级 bundle 只描述差异

板级 bundle（例如 `pkgs/bundles/rpi`）负责：

- 选择目标 CPU 架构/三元组、内核配置/设备树等板级参数；
- 列出目标系统所需的用户态包与板级组装包，构造 TargetPkgs；
- 从 HostPkgs 与 TargetPkgs 中为每个分区显式选取内容，构造镜像包；
- 把镜像包列表返回给 CLI，作为一次性提交给 executor 的根目标。

通用的 HostPkgs/TargetPkgs 组织方式、镜像包和多目标提交机制由公共代码提供，
不在每个板级 bundle 中重复实现。
