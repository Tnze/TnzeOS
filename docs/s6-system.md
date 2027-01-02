# s6 系统基础包框架

本文定义 `pkgs/bundles/s6init` 的设计：通过一次 `NewS6Init` 调用构造一套基于 s6 的
完整初始化和服务管理组件，并允许用户通过返回对象配置 longrun / oneshot 服务。

## 1. 目标与非目标

目标：

- 调用 `NewS6Init(...)` 得到一个实现 `build.Pkg` 的 `*S6InitBundle`，它代表
  s6 系统的**配置文件包**：安装它即可把 s6 初始化配置文件（`/etc/s6-linux-init/...`、
  `/etc/s6-rc/...`、`/sbin/init` 等）加入 rootfs，同时通过 `InstallSysroot`
  把 `skalibs`、`execline`、`s6`、`s6-linux-init`、`s6-rc` 作为运行时依赖带入
  构建图和最终 rootfs。
- 启动脚本完全由框架生成（`rc.init` / `rc.shutdown`）；用户不提供自定义 skel
  目录，只通过框架接口向脚本中插入自定义命令。
- 用户可以在 `S6InitBundle` 上通过 `AddLongrun` / `AddOneshot` 添加服务，并配置
  启动/关闭命令、依赖等属性；服务定义由框架转换为 s6-rc source，并在构建期用
  宿主版 `s6-rc-compile` 编译。
- 交叉编译时，构建期需要运行的工具（`s6-linux-init-maker`、`s6-rc-compile`）
  使用宿主架构的中间包；最终 rootfs 只包含目标架构的系统内容。
- 生成的构建 Plan 必须确定：`Evaluate` 中不能直接遍历 map 或其他无序结构；
  构建产物本身不要求位级可复现。

非目标（首版）：

- 不实现运行期服务管理动态 API（例如在线 `AddService`）；
- 不自动为每个服务包装日志管线（不强制生成 logger 服务）；
- 不支持自定义标准路径（`/run/service`、`/run/s6-rc` 等固定使用标准路径）；
- 不支持用户提供或替换 skel 目录 / 启动脚本；只支持框架生成的脚本和自定义命令
  插入接口；
- 不提供 `s6-linux-utils` 等可选 skarnet 包的封装（需要时可后续加入
  `pkgs/build/skarnet`）。

## 2. 包结构

| 位置 | 职责 |
|---|---|
| `pkgs/build/skarnet/skalibs.go` | `SkalibsPkg` 及 `SkalibsFromSource` |
| `pkgs/build/skarnet/execline.go` | `ExeclinePkg` 及 `ExeclineFromSource` |
| `pkgs/build/skarnet/s6.go` | `S6Pkg` 及 `S6FromSource` |
| `pkgs/build/skarnet/linuxinit.go` | `S6LinuxInitPkg` 及 `S6LinuxInitFromSource` |
| `pkgs/build/skarnet/s6rc.go`（新增） | `S6RCPkg` 及 `S6RCFromSource` |
| `pkgs/bundles/s6init/`（新增） | `NewS6Init`、`S6InitBundle`、服务定义与生成逻辑 |

`s6-svscan`、`s6-log`、`s6-setuidgid` 等属于 `s6` 包，不需要单独的 recipe。
`pkgs/build/skarnet` 的每个 recipe 都需要提供 `FromSource` 构造函数，并为
`s6-rc` 在源码索引（`cmd/index/local.json` 等）中补上源码条目。

## 3. skarnet 包的 FromSource

每个 skarnet recipe 提供统一风格的构造函数：

```go
func SkalibsFromSource(hostPkgs, targetPkgs build.PkgProvider, sourceManager *source.SourceManager, triplets gnu.PlatformTriplets) (*SkalibsPkg, error)
func ExeclineFromSource(hostPkgs, targetPkgs build.PkgProvider, sourceManager *source.SourceManager, triplets gnu.PlatformTriplets) (*ExeclinePkg, error)
func S6FromSource(hostPkgs, targetPkgs build.PkgProvider, sourceManager *source.SourceManager, triplets gnu.PlatformTriplets) (*S6Pkg, error)
func S6LinuxInitFromSource(hostPkgs, targetPkgs build.PkgProvider, sourceManager *source.SourceManager, triplets gnu.PlatformTriplets) (*S6LinuxInitPkg, error)
func S6RCFromSource(hostPkgs, targetPkgs build.PkgProvider, sourceManager *source.SourceManager, triplets gnu.PlatformTriplets) (*S6RCPkg, error)
```

约定：

- 源码通过 `sourceManager.Fetch("<name>")` 获取；同一 tarball 被宿主版和目标版
  复用时，`SourceManager` 会返回同一个 `*source.SourcePkg`。
- 构建工具、编译器和 binutils 从 `hostPkgs` 获取（沿用现有 recipe 的
  `build.Assign` / `build.SelectToolchain` 风格）。
- 目标 sysroot 依赖从 `targetPkgs` 获取：
  - `KernelHeaders`：`linux-headers`；
  - skarnet 链式依赖（`skalibs`、`execline`、`s6`）同样按包名从 `targetPkgs`
    获取，调用方通过 `build.MultiProvider` 把前序构建出的包加入 provider。
- 目标 libc 及 libgcc/libstdc++ 等不单独声明：recipe 遍历 `CC.RuntimeDeps` 并
  逐个 `InstallSysroot`（见 [build-model.md](build-model.md)）。板级 bundle 负责把
  `targetPkgs` 中的 libc 等填入工具链的 `RuntimeDeps`。
- `Target` 从 `triplets` 推导：宿主版本使用宿主 triplet（native，`Target` 为空），
  目标版本使用目标 triplet。
- 目标版本与宿主版本最终都以独立 `build.Pkg` 节点存在于图中；它们的包名保持
  recipe 默认名（`skalibs`、`execline`、`s6`、`s6-linux-init`、`s6-rc`），二者出现在
  不同的 provider 链中。

### 3.1 `s6-rc` 的 `s6-rc-update` 开关

`S6RCPkg` 通过 `ExcludeUpdate` 字段控制是否在安装后删除 `s6-rc-update`。
`S6InitBundle.InstallSources` 默认 `false` 时选用带 `ExcludeUpdate` 的目标
`s6-rc` 包变体；设为 `true` 时选用完整变体，并在输出中额外保留
`/etc/s6-rc/source`。

## 4. `NewS6Init` 与 `S6InitBundle`

### 4.1 构造签名

```go
func NewS6Init(
    hostPkgs, targetPkgs build.PkgProvider,
    sourceManager *source.SourceManager,
    targetTriplet string,
) (*S6InitBundle, error)
```

- `hostPkgs`：构建机上运行的宿主机工具和工具链（来自板级 HostPkgs）。
- `targetPkgs`：目标侧已有的包集合，提供 `linux-headers`、libc 等构建 skarnet
  目标包所需的 sysroot 依赖；s6init 不自行构造 libc 等基础包，目标 libc 等运行时
  依赖经 `CC.RuntimeDeps` 带入。
- 调用方不传入 skel 目录；传给宿主版 `s6-linux-init-maker` 的 `-f` 目录由框架
  内部生成（见第 6 节）。
- `sourceManager`：用于获取 skarnet 源码。
- `targetTriplet`：目标 GNU triplet（例如 `arm-linux-gnueabihf`）。宿主 triplet
  由 `runtime.GOARCH` 经 `gnu.TargetTriplet` 推导。
- 后续必要的参数直接追加到函数尾部，不引入 Option 函数式选项。

### 4.2 内部构造的包

`NewS6Init` 内部按依赖顺序调用 `FromSource`，构造两套包：

**目标架构（最终 rootfs 运行时依赖，`InstallSysroot`）**：

- `skalibs`
- `execline`
- `s6`
- `s6-linux-init`
- `s6-rc`

**宿主架构（构建期工具，仅 `InstallBuild`）**：

- 同上五个包的宿主架构版本，用于得到可运行的 `s6-linux-init-maker` 和
  `s6-rc-compile`。

宿主包只作为构建过程的中间包进入构建根 `/`，不进入最终 bundle / rootfs；
目标包以 `InstallSysroot` 作为 `S6InitBundle` 的运行时依赖，因此最终 rootfs
只需要安装 `*S6InitBundle` 就能获得完整 s6 运行环境（编译出的工具与库通过运行时
闭包合并到 `/sysroot`）。

目标版 `s6-linux-init` / `s6-rc` 包按上游 `make install` 安装其内容；如果最终
rootfs 不需要目标架构的 `s6-linux-init-maker` / `s6-rc-compile`，由后续的 rootfs
过滤（见 `docs/rootfs-strip.md`）或 recipe 选项处理，不影响宿主中间包的设计。

### 4.3 `S6InitBundle` 的包身份

`S6InitBundle` 实现 `build.Pkg`（不实现 `build.PkgProvider`），表示它应当被整体
安装：

- `Category()` 返回 `build.CategoryDefault`；
- `PkgName` 默认 `"s6init"`，`PkgVersion` 默认 `"1"`，允许用户覆盖；
  可覆盖的仅是配置文件包本身，包含可执行文件的 skarnet 包保持标准名字和版本；
- `Evaluate` 中不修改自身状态；`AddLongrun` / `AddOneshot` 必须在首次
  `Evaluate` 前调用完毕。

### 4.4 组件与 SBOM

`S6InitBundle` 实现 `compliance.ComponentPkg`，其 `Components()` 返回
`[]license.Component{license.ProjectComponent()}`（生成的服务定义、rc 脚本和
配置属于项目自有内容）。用户通过服务对象或 `AddInitCommand` /
`AddShutdownCommand` 提供的命令配置也按项目内容处理；目标 skarnet 包作为
`InstallSysroot` 依赖自动把各自组件带入组件闭包。

## 5. 构建期流程与输出

`S6InitBundle.Evaluate` 按以下步骤录制 Plan：

1. `InstallBuild` 宿主架构 skarnet 中间包（产生 `s6-linux-init-maker`、
   `s6-rc-compile` 等）。
2. `InstallSysroot` 目标架构 skarnet 包（`skalibs`、`execline`、`s6`、
   `s6-linux-init`、`s6-rc`）。
3. 生成框架默认 skel 目录（内含生成的 `rc.init`、`rc.shutdown`、`runlevel`、
   `rc.shutdown.final` 及用户插入的自定义命令），调用宿主版
   `s6-linux-init-maker`（`-f <skel>`、`-d /dev`）生成
   `/etc/s6-linux-init/current`，并把其 `bin/` 下的启动器拷贝到 `/usr/sbin`
   （合并 `/usr` 布局下 `/sbin -> usr/sbin`，因此 rootfs 中即 `/sbin/init`）。
   实现时使用 maker 默认的 `-c /etc/s6-linux-init/current`，保证生成的脚本里
   记录的实例路径是最终 rootfs 路径。
4. 按服务定义确定性地生成 s6-rc source 树，调用宿主版 `s6-rc-compile` 编译到
   输出目录的 `/etc/s6-rc/compiled/current`。
5. 默认只把 `/etc/s6-rc/compiled` 放入输出；当 `InstallSources` 为 `true` 时，
   同时把 source 树安装到 `/etc/s6-rc/source`。

输出路径（固定标准路径）：

- `/usr/sbin/init`（经 `/sbin -> usr/sbin` 可见为 `/sbin/init`）
- `/etc/s6-linux-init/current/...`
- `/etc/s6-rc/compiled/current/...`
- 可选：`/etc/s6-rc/source/...`

`/run/service`、`/run/s6-rc` 等运行期目录由 s6 运行时程序创建/使用，不放入包输出。

确定性要求：

- 服务名、依赖名、bundle 成员及生成文件的顺序必须确定，不能依赖 map 遍历顺序；
- 命令参数、生成文件内容和顺序必须只由输入配置决定；
- `InputFS` 的录制顺序已经是确定的（按路径排序）；
- 不要求 `s6-rc-compile` 或最终镜像产物本身位级可复现，只要求 Plan 稳定，避免
  不必要的构建缓存失效。

## 6. 默认启动脚本与挂载职责

### 6.1 框架生成的脚本与自定义命令

启动脚本只有一个来源：框架内部生成默认 `rc.init` / `rc.shutdown` 以及
`s6-linux-init-maker` 需要的 skel 目录，不支持用户提供或替换 skel / 脚本的
方案。生成的文件由框架直接以正确的权限写入（脚本为 `0755`）。

需要定制时，用户在 `S6InitBundle` 上调用：

```go
func (b *S6InitBundle) AddInitCommand(argv ...string) error
func (b *S6InitBundle) AddShutdownCommand(argv ...string) error
```

- 命令以 argv 形式提供，由框架写入生成的脚本（execline 语法），不经过 shell
  解析；需要 shell 语义时可自行传入 shell 的 argv（如 `sh`、`-c`、`...`，前提
  是 rootfs 中存在该 shell）。
- 多次调用按调用顺序插入，命令顺序确定，不进行排序。
- `AddInitCommand` 插入到 `rc.init` 中、框架完成 s6-rc 初始化之后且启动
  `default` bundle 之前的固定位置。
- `AddShutdownCommand` 插入到 `rc.shutdown` 中、框架停止服务/收尾之前的固定
  位置。
- 命令内容参与构建 Plan 哈希；首次 `Evaluate` 后不能再调用。
- 默认 `rc.init` 负责挂载 `/proc`、`/sys`、`/tmp`，初始化并启动 s6-rc 默认
  bundle；`rc.shutdown` 负责停止服务和退出清理。具体命令遵循 s6-linux-init /
  s6-rc 的标准用法。

### 6.2 挂载职责

s6 和 s6-rc 本身按上游设计都不挂载文件系统：s6 负责进程监督，s6-rc 负责服务
管理，挂载属于 init 流程（s6-linux-init 的早期准备、生成的 rc.init 或产品自身
的初始化配置）的职责。具体分工如下：

- `/run`：由 `s6-linux-init` 在 stage 1 早期自动处理。默认会先卸载已有的
  `/run`，再在 `/run` 上挂载 tmpfs，并把 maker 生成的 `run-image` 复制进去；
  `-n` 改为直接 remount，`-N` 完全不处理。框架使用默认行为（不传 `-n` /
  `-N`），不要求 initramfs 提前挂载 `/run`；如果产品 initramfs 预先挂载了
  `/run`，需要自行改用 `-n` 才能保留其中的数据。
- `/dev`：`s6-linux-init` 默认假设内核在启动时已经自动挂载 devtmpfs。框架
  调用 `s6-linux-init-maker` 时固定传入 `-d /dev`，由 `s6-linux-init` 负责
  挂载 devtmpfs，不依赖内核的自动挂载配置。
- `/proc`、`/sys`、`/tmp`：不由 s6 或 s6-rc 挂载。框架生成的默认 `rc.init`
  在 stage 2 初始化中通过 `foreground { mount ... }` 挂载 `/proc`、`/sys` 和
  tmpfs 的 `/tmp`；`foreground` 不会因命令失败而终止脚本，因此已挂载时保留原有
  挂载并继续执行，随后初始化 s6-rc 并启动 `default` bundle。`mount` 命令由板级
  rootfs 的基础用户态提供，不属于 skarnet 包。
- `/var`（特别是 `/var/log`）：属于板级/产品存储策略，不由 s6 或 s6-rc 挂载。
  当前 EROFS rootfs 下是否提供可写 `/var`、用 tmpfs 还是 overlay，由产品定义
  决定（参见 `docs/rpi-zero-w.md` 的待确认项）。框架默认不依赖 `/var` 可写；
  需要持久日志的产品可以通过 `AddInitCommand` 或 oneshot 服务处理。

initramfs 的职责仍然是找到并挂载 rootfs、执行 `switch_root`。如果 initramfs
阶段自身需要 `/proc`、`/sys`、`/dev`，可以临时挂载（这是通用发行版中常见的
做法，但并非必须），switch_root 后也可以由生成的 `rc.init` 确保这些文件系统
已挂载。特别地，`/run` 不应由 initramfs 代替 `s6-linux-init` 管理；
`docs/rpi-zero-w.md` 的 initramfs `/init` 计划不需要额外挂载 `/run`。

## 7. 服务定义：`AddLongrun` / `AddOneshot`

### 7.1 添加服务

```go
func (b *S6InitBundle) AddLongrun(name string) (*LongrunService, error)
func (b *S6InitBundle) AddOneshot(name string) (*OneshotService, error)
```

- 名称非法（空、包含路径分隔符等）或重名时立即返回错误；
- 返回的服务对象提供给用户继续配置，方法返回自身以支持链式调用；
- 依赖引用的服务名是否存在、依赖环等问题在 `Evaluate` 生成 source 树前统一
  校验并返回错误。

### 7.2 服务对象方法（首版）

公共能力：

- `DependOn(services ...string)`：声明 s6-rc 依赖。

`LongrunService`：

- `Environment(name, value string)`：配置服务 `env/` 目录中的变量；
- `Command(argv ...string)`：配置 `run` 命令；
- `Script(script string)`：直接提供 `run` 脚本内容；
- `NotificationFD(fd int)`：配置就绪通知 fd；
- `TimeoutFinish(d time.Duration)`：配置 s6-supervise 的 finish 超时。

`OneshotService`：

- `Up(argv ...string)`：配置 `up` 命令；
- `Down(argv ...string)`：配置 `down` 命令；
- `UpScript(script string)` / `DownScript(script string)`：直接提供脚本内容。

`argv` 形式生成基于 execline 的脚本（`execline` 是框架保证存在的运行时依赖）；
脚本按标准 s6-rc source 目录结构写入服务定义，并设置可执行权限。

首版不自动为每个服务创建 logger 服务；长运行服务的标准输出/错误由 s6-svscan
的 catch-all logger 接管。后续可以在服务对象上增加日志配置能力。

### 7.3 默认 bundle

`Evaluate` 自动创建一个名为 `default` 的 s6-rc bundle，包含所有通过
`AddLongrun` / `AddOneshot` 添加的服务（按名字排序）。生成的 `rc.init` 启动
这个默认 bundle。需要按需启动/分组服务的扩展（`AddBundle` 等）留待后续需求。

### 7.4 服务 source 结构

服务定义在构建期临时目录中生成，遵循 s6-rc 的标准结构，例如：

- `/etc/s6-rc/source/<name>/type`：`longrun` 或 `oneshot`；
- `/etc/s6-rc/source/<name>/run`（longrun），`up` / `down`（oneshot）；
- `/etc/s6-rc/source/<name>/dependencies.d/<dep>`；
- `/etc/s6-rc/source/<name>/notification-fd` 等可选文件；
- `/etc/s6-rc/source/default/contents.d/<name>`。

最终由 `s6-rc-compile` 编译为 `/etc/s6-rc/compiled/current`；只有开启
`InstallSources` 时才把 source 目录保留到输出中。

## 8. 与镜像和板级 bundle 的集成

典型用法：

```go
s6, err := s6init.NewS6Init(hostPkgs, targetPkgs, sourceManager, "arm-linux-gnueabihf")
if err != nil {
    return nil, err
}
// 可选：添加服务
svc, err := s6.AddLongrun("sshd")
if err != nil {
    return nil, err
}
svc.Command("/usr/sbin/sshd", "-D")

rootfs, err := images.NewEroFSImage(hostPkgs, s6, /* 其他目标包 */)
```

`s6` 作为 `images.NewEroFSImage` 的一个 `Pkg` 传入即可；它输出生成文件，并通过
`InstallSysroot` 的运行时闭包把目标 skarnet 包合并进 `/sysroot`。板级 bundle
仍负责选择 libc、基础用户态工具、内核模块等其他 rootfs 内容。
