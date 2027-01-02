# 构建模型：Pkg、BuildContext 与依赖声明

本文档定义新的包定义与构建模型：

- `Pkg` 不再提供 `Descriptor()`，包的身份由 `Name`、`Version`、`Category` 和 `Evaluate` 实际录制的内容共同决定；
- 依赖关系不再写在结构体 tag 里，而是在 `Evaluate` 中通过 `BuildContext` 显式声明；
- `Evaluate` 只负责录制构建步骤和依赖，不执行命令；
- Executor 内部录制出计划、计算哈希并解释执行；中间表示（Plan/Step）是 Executor 的内部实现细节，不向包实现暴露。

## 背景

旧模型中，`Evaluate(ctx)` 直接执行整个构建过程，而包哈希由 `PkgDesc` / 反射结构体字段生成：

- 修改 `Evaluate` 中的构建命令但未改字段时，哈希不变，可能错误复用旧产物；
- 需要用 `ExtraConfig`、`HashString` 手工补充影响构建配置，容易遗漏；
- 依赖图完全由 `Descriptor()` 预先生成，`Evaluate` 内看不到依赖声明。

新模型把 `Evaluate` 的调用过程本身作为包的描述：`Evaluate` 通过 Context 做的全部声明和操作，
就是构建所需信息的唯一来源。

## Pkg 接口

```go
type Pkg interface {
	Name() string
	Version() string
	Category() PkgCategory
	Evaluate(ctx BuildContext) error
}
```

约定：

- `Name()`、`Version()`、`Category()` 是包的基本标识；`Category` 仍为 `out`、`src`、`prebuilts`。
- 不再有 `Descriptor()`、`PkgDesc`、`ExtraConfig`、`HashString`。
- `(Name, Version, Category)` **不唯一标识一个包**：不同配置的变体（例如不同 triplet 的 GCC、
  host/target Python）可能同名同版本同 category。真正的身份是包含录制结果和依赖身份的
  `FullDigest`（见"哈希与身份"）。
- `CategoryPrebuilt` 是外部预构建产物：不调用 `Evaluate`，仍然按 `name-version` 定位目录，
  目录存在即视为可用。
- 现在很多包结构体有 `Name`/`Version` 字段，会与接口方法冲突；可嵌入类似
  `build.PkgBase` 的基础类型（保存名字、版本、category 并提供方法），或重命名字段。
- 构造期字段解析使用 `build.Assign` / `build.AssignOptional`
  （以及 `build.Require` / `build.Optional`）显式完成；不再使用结构体 tag 或反射填充。
  多个解析错误用标准库 `errors.Join` 汇总。
  依赖角色仍然只由 `Evaluate` 中的 Context 调用决定。

### Evaluate 的约束

`Evaluate` 在当前模型里是**录制函数**，不是执行函数：

1. **纯函数、确定性**：相同包、相同配置下多次调用，录制出的依赖和步骤必须完全一致。
2. **不产生宿主副作用**：不执行命令、不读 `Run` 的执行结果、不创建临时文件；
   生成文件内容应使用 `InputString` / `InputBlob` / `InputFS`。
3. **所有影响产物的配置都必须体现在 Context 调用中**：命令行参数、环境变量、输入内容、
   依赖声明。仅仅存在于结构体字段里但从未被 `Evaluate` 使用的值不影响产物，也不影响哈希。
4. **依赖必须显式声明**：凡是需要先构建、需要挂载或需要作为输入使用的包，
   都必须调用 `InstallBuild` / `InstallSysroot` / `InputPkg` 之一。
5. **不嵌入 `context.Context`**：`BuildContext` 不是 Go 运行上下文；取消、超时和进程执行
   由 Executor 在执行阶段负责。

## 依赖声明

依赖角色分为三种：

```go
InstallBuild(pkg Pkg)   // 构建期 host 工具：进入构建容器的 /
InstallSysroot(pkg Pkg) // 目标包：进入构建容器的 /sysroot
InputPkg(pkg Pkg, target string) (string, error) // 先构建，再由 Input 显式挂载
```

`InstallBuild` / `InstallSysroot` 不返回路径：工具通过 `PATH` 使用，目标库和头文件通过
`--sysroot=/sysroot` 查找。需要明确拿到某个包输出目录的路径时，使用 `InputPkg`。

### sysroot 与 runtime 统一

不再有独立的 `runtime` 依赖角色。依赖按安装位置分为两条声明路径：

- `InstallBuild(pkg)`：构建期 host 工具，安装到构建根 `/`；**不构成产物的运行时依赖**；
- `InstallSysroot(pkg)`：目标包，安装到目标 `/sysroot`；同时它就是当前包的
  **运行时依赖声明**。原来 `sysroot` 和 `runtime` 中属于目标系统的依赖都归到这里。

最终 rootfs 打包阶段再决定哪些文件需要保留，例如统一剥离头文件、静态库、调试信息，
或未来拆分为 `libfoo` / `libfoo-dev` 变体（具体方案见
[rootfs-strip.md](rootfs-strip.md)）。内核头文件这类纯头文件包使用 `InstallSysroot`，
不再需要单独角色。

### 传递依赖规则

这里的"传递依赖"是图论意义上的闭包：从某个包出发，沿依赖边递归可达的全部包的集合
（不是 Go 语言或函数式编程中的 closure）。定义运行时依赖集合：

```text
runtimeDepSet(p) = p 加上 p 的 Evaluate 中递归 InstallSysroot 的所有包
```

对于包 A 的构建环境：

- **构建根 `/`**：对 A 的每个 `InstallBuild(b)`，放入 b 本身及其 `runtimeDepSet(b)`。
  这样当 b 作为构建工具运行时，它自己的运行时依赖也能在 `/` 中找到。
  **不沿 b 的 `InstallBuild` 边递归**：b 的构建工具不是 A 需要的内容。
- **目标 sysroot `/sysroot`**：对 A 的每个 `InstallSysroot(t)`，放入 `runtimeDepSet(t)`。
- **输入依赖**：`InputPkg(pkg, target)` 只保证 `pkg` 先构建并把其输出显式挂到 `target`；
  不会把 `pkg` 或它依赖的包自动放进 `/` 或 `/sysroot`。
- `InstallBuild` 和 `InstallSysroot` 不再形成两条独立递归闭包：`InstallBuild` 只取直接
  声明的工具包，其运行时依赖统一来自 `InstallSysroot` 边；`InputPkg` 边两者都不进入。

GCC 的运行时库（GMP/MPFR/MPC/libc）通过 `InstallSysroot` 声明：

- 构建 GCC 自身时，它们被挂到 `/sysroot` 供配置和链接使用；
- 当 GCC 作为构建工具被其他包 `InstallBuild` 时，executor 会把
  `runtimeDepSet(GCC)` 一起放入 `/`，因此运行 GCC 所需的库仍然可用。
- 这些依赖不需要再额外用 `InstallBuild` 声明，`InstallBuild` 的依赖不会作为运行时依赖传播。

构建 GCC 时需要调用目标 binutils（`as`/`ld`/`ar` 等）；这些工具运行在构建机上，
因此通过 `InstallBuild` 进入构建根 `/` 并从 `PATH` 调用，`/sysroot` 中的目标文件
不会在构建阶段执行。使用编译工具链的配方需要目标 binutils 时，也通过各自的
`BinUtils` 字段 `InstallBuild` 对应的 binutils。

编译器工具链通过 `build.Toolchain.RuntimeDeps` 携带“用它编译出的软件还需要什么
运行时依赖”（目标 libc、libgcc_s 等）。recipe 在 `Evaluate` 里遍历
`CC.RuntimeDeps` 并逐个 `InstallSysroot`，不再为每个包单独声明 `LibC`；不同目标
libc 的 GCC 可以返回不同的依赖，静态或 freestanding 工具链（gcc-initial、内核用的
Clang）返回空列表。这些包同样构成当前包的运行时闭包，所以当前包作为工具被其他包
`InstallBuild` 时，其运行所需的库也会一起进入 `/`。

## BuildContext

```go
type BuildContext interface {
	// 依赖声明与构建环境
	InstallBuild(pkg Pkg)
	InstallSysroot(pkg Pkg)

	// 输入（只读）。都返回容器内可直接使用的路径。
	InputPkg(pkg Pkg, target string) (string, error)
	InputString(content, target string) (string, error)
	InputBlob(data []byte, target string) (string, error)
	InputFile(path, target string) (string, error)
	InputFS(fsys fs.FS, target string) (string, error)

	// 输入（可写：构建期间可写、后续 Run 可见、不修改原始输入）
	WritableInputPkg(pkg Pkg, target string) (string, error)
	WritableInputString(content, target string) (string, error)
	WritableInputBlob(data []byte, target string) (string, error)
	WritableInputFile(path, target string) (string, error)
	WritableInputFS(fsys fs.FS, target string) (string, error)

	// 环境与命令
	SetEnv(name, value string)
	Symlink(target, linkName string)
	Output() string
	WorkDir() string
	JobServer() string
	Run(desc string, command ...string) error
	SetRootWritable() error
}
```

### Input 系列语义

所有 `Input*` 方法：

- `target` 是容器内路径：绝对路径保持不变；相对路径解析到 `/build` 下；
- 若 `target` 已被其他输入占用，在最后一段追加 `.1`、`.2` 等后缀；
- 返回解析后的容器内绝对路径，可直接用于后续命令；
- 只是声明输入/操作，不立即执行命令或创建宿主文件。

| 方法 | 输入来源 | 是否声明依赖 | 说明 |
|---|---|---|---|
| `InputPkg(pkg, target)` | 另一个包的输出目录 | 是（input 依赖，先构建） | 只读挂载 `pkg` 的输出目录 |
| `InputString(s, target)` | 字符串 | 否 | 以 UTF-8 字节写成普通文件，默认权限 `0644` |
| `InputBlob(b, target)` | `[]byte` | 否 | 写成普通文件，默认权限 `0644` |
| `InputFile(path, target)` | 宿主机文件 | 否 | `path` 相对 Executor 的 `targetDir`，必须是常规文件，不允许越界路径 |
| `InputFS(fsys, target)` | `fs.FS` | 否 | 把 FS 的完整目录树作为目录输入 |

`WritableInput*` 对应语义：

- 构建期间可通过挂载路径写入，写入对同一包后续的 `Run` 可见；
- 原始输入（依赖输出、宿主文件、字符串/字节、FS）不会被修改；
- 目录输入（`WritableInputPkg`、`WritableInputFS`、指向目录的场景）用 overlayfs 实现，
  upper/work 保存在该包的宿主工作目录下；
- 单文件输入（`WritableInputString` / `WritableInputBlob` / `WritableInputFile` 的常规文件）
  在包私有区域生成可写副本再挂载，避免直接修改来源；文件语义与 overlay 一致；
- 包实现不感知 upper/work 或副本的宿主路径；
- 编译期间需要源码可写时应直接使用 `WritableInput*`，不要先用只读 `Input*` 挂载、
  再用 `cp` 把源码复制到可写位置（仅在把输入打包进 `ctx.Output()` 时允许 `Input*` + `cp`）。

### 输入内容的录制与快照

为了哈希稳定且执行时与录制内容一致：

- `InputString` / `InputBlob`：内容直接参与录制和哈希；执行时由 Executor 内容寻址落盘。
- `InputFile`：录制时记录相对路径与**文件内容摘要**，并保存内容快照（或执行前校验摘要），
  避免录制后宿主文件被改动导致哈希与实际内容不一致。摘要会缓存到 target 目录下的
  `file-hashes.json`：按相对路径记录文件 mtime、大小与 SHA3-256 摘要，下一次运行时若
  mtime 与大小未变化则直接复用缓存摘要，否则重新计算。
- `InputFS`：录制时按确定顺序遍历 FS，记录目录树（路径、文件权限、内容摘要），
  执行时使用录制时快照，而不是再次读取可能变化的原 FS。
  - 支持常规文件和目录；如果 FS 实现了链接相关接口（如 `fs.ReadLinkFS`），可记录符号链接；
    不支持的 FS 条目类型在录制时报错。
  - `os.DirFS` 等可变来源在录制时被固化为快照。

### 固定容器路径

| 方法 | 返回值 |
|---|---|
| `Output()` | `/output` |
| `WorkDir()` | `/build` |
| `JobServer()` | `/tmp/jobserver` |

Executor 把宿主机 JobServer FIFO `--bind` 到 `/tmp/jobserver`（位于 `--tmpfs /tmp` 之后），
使输出命令和哈希中不出现随机路径。

`Run(desc, command...)` 的 `desc` 是当前操作的简要说明（如 `configure`、`make`、
`make-install`），作为日志文件命名的 hint，不参与构建内容哈希。

## Executor 内部：Plan 与录制

以下内容只是 Executor 的内部实现，不属于 `Pkg`/`BuildContext` 公开 API。

- `Evaluate(ctx)` 在录制 Context 中调用一次，得到：
  - 依赖声明列表（build / sysroot / input 及各自目标包）；
  - 按调用顺序记录的步骤：设置环境变量、符号链接、输入步骤、执行命令、可写根标记等；
  - 每个输入步骤解析后的来源：包引用、字符串/字节内容、宿主文件快照、FS 树快照。
- 录制 Context 的 `Input*` 立刻返回容器内路径（如 `/build/source`），不需要提前知道依赖的
  输出目录；`InputPkg` 记录下包引用，在解析依赖身份时处理。
- 计划是纯数据：只保存字符串、字节、数字、内容摘要和依赖标识等值数据，不持有 `Pkg`、
  `fs.FS`、函数值或任何其他运行时对象。`InputFS` 在录制时就被固化为树快照，
  `InputPkg` 的包引用会被解析为依赖的 `FullDigest`（或内容寻址路径）。
- Executor 对内部计划做校验：未知步骤、未声明的非法输入、非法 target、空命令等在录制/校验阶段报错。

## 哈希与身份

### 计划哈希

Executor 内部计划按调用顺序做规范编码：

- 域分隔与 schema/executor 语义版本号；
- 包的 `Name`、`Version`、`Category`；
- 每一步的类型 tag 与字段（环境变量、符号链接、命令参数、输入来源、target、writable 等）；
- 输入内容摘要：
  - `InputString` / `InputBlob` 哈希内容；
  - `InputFile` 哈希路径与内容摘要；
  - `InputFS` 哈希目录树清单（路径、模式、内容摘要）；
  - `InputPkg` 哈希对应依赖的身份。

### 完整身份

```text
FullDigest(pkg) =
    H( identityVersion
     || Name || Version || Category
     || planHash(pkg)
     || 所有依赖的 (role, FullDigest(dep)) )
```

说明：

- 依赖包括 `InstallBuild`、`InstallSysroot` 和 `InputPkg` 声明的所有包；
- 依赖的 `FullDigest` 递归计算，因此依赖的 `Evaluate` 改动会让父包失效，
  即使该依赖没有出现在父包自己的命令参数里；
- 解析顺序是自底向上：先录制依赖、计算其 `FullDigest`，再完成父包哈希；
  需要做 memo 与环检测；
- 两个包即使 `Name/Version/Category` 相同，只要录制行为或依赖不同，`FullDigest` 就不同。

### 输出目录

```text
默认 / 源码包：${TARGET}/<category>/<name>-<version>-<hex(FullDigest)>
prebuilt：     ${TARGET}/prebuilts/<name>-<version>
```

- 输出目录存在即代表以该完整身份构建过，Executor 跳过重复构建。
- 引入新的计划哈希后旧目录名不再匹配，需要一次全量重建；哈希带版本号，后续语义变化可整体失效。
- 包代码不再使用 `build.OutputPath` / `build.FullName` 计算依赖路径，改用 `InputPkg`；
  CLI 打印最终产物路径时由 Executor 提供解析结果（prebuilt 仍可按 `name-version` 计算）。

## Executor 流程

1. **录制**：创建录制型 `BuildContext`，调用 `pkg.Evaluate(ctx)`；收集依赖声明、输入和步骤。
2. **解析**：递归录制并解析所有依赖，检测环，计算依赖的 `FullDigest` 和父包的 `FullDigest`。
3. **调度**：构建所有声明的依赖（build / sysroot / input 都先于本包）；按 `FullDigest` 去重和跳过。
4. **准备**：获取 JobServer token，准备 tmp/build/log 目录，合并 buildroot（`/`）与 sysroot（`/sysroot`）。
5. **执行**：按顺序解释录制步骤：
   - 设置环境变量/符号链接/可写根标志；
   - 准备输入挂载（只读 bind、overlay 或私有副本）；
   - 遇到 `Run` 时拼装 bwrap 参数并执行，写日志；
   - 成功后把输出目录重命名到最终位置。
6. **清理/错误传播**：失败不写入缓存，通过 `context.WithCancelCause` 取消其他任务。

Executor 在 `Build` 期间对 target 目录本身持有排他文件锁（打开目录 fd 后 Linux `flock`），
防止多个构建进程同时操作同一个 target 目录；第二个构建进程会直接报错退出。

root 合并、sysroot 合并、JobServer、日志与 bwrap 参数拼装等实现可继续沿用当前 Executor 的方式，
只是执行对象从"直接调用 `Evaluate`"变成"解释录制出的步骤"。

## 迁移改造点

- `build/build.go`、`build/desc.go`：删除 `PkgDesc`、`Descriptor`、`ExtraConfig`、`HashString`；
  `Pkg` 改为 `Name/Version/Category/Evaluate`；新增 `BuildContext` 的 `Install*` / `Input*` 系列方法。
- 各 `pkgs/build/*`：增加 `Name/Version/Category`（可用 `PkgBase`）；`Evaluate` 中显式调用
  `InstallBuild` / `InstallSysroot` / `InputPkg` 等；去掉 `Descriptor()` 和 `build.HashString`。
- `pkgs/build/gnu/gcc`：GMP/MPFR/MPC/libc/binutils 等运行时依赖使用 `InstallSysroot` 声明；
  当 GCC 被 `InstallBuild` 作为构建工具时，其 `runtimeDepSet` 会一并放入 `/`。
- `pkgs/prebuilt`：`RuntimeDeps` 只通过 `InstallSysroot` 声明，不再同时 `InstallBuild`。
- `build/exec/`：实现录制 Context、内部计划与哈希、传递依赖集合计算、步骤解释执行、固定 JobServer 路径。
- `pkgs/source`：源码 tarball 改为 `InputFile`（带内容摘要）。
- `pkgs/build/gnu/diffutils`、`pkgs/build/python`：`config.site` 改为 `InputString`（或 `InputBlob`），删除 `os.CreateTemp`。
- `pkgs/build/gnu/gcc/sysroot.go`：使用 `InputPkg` 暴露输入，不再使用 `build.FullName` 拼 target 名。
- `cmd/bootstrap/tarball.go`：bundle 成员使用 `InputPkg` 声明并挂载。
- `cmd/bootstrap/main.go`、`cmd/clang/main.go`、`pkgs/prebuilt`：最终输出路径改从 Executor 获取或按
  prebuilt 规则计算。
- `build/deps.go`：提供 `PkgProvider`、`Assign` / `AssignOptional`、
  `Require` / `Optional`；结构体不再使用 `dep-type` / `dep-name` 标签。
- 文档：同步更新 `DESIGN.md`、`docs/building-enviroment.md`。

## 已确定的设计选择

- `Pkg` 不再基于 `Descriptor`，依赖图由 `Evaluate` 中的声明提取。
- `Evaluate` 惰性录制，Executor 执行内部计划；`Plan` 不公开。
- 依赖声明为 `InstallBuild` / `InstallSysroot`（加 `InputPkg` 表达输入依赖），
  不再有独立 runtime 角色；运行时依赖由 `InstallSysroot` 表达，构建根中的工具包
  只附带其 `runtimeDepSet`。
- 输入 API 命名为 `InputPkg` / `InputString` / `InputBlob` / `InputFile` / `InputFS` 及对应
  `WritableInput*` 版本。
- 固定 `JobServer()` 容器路径为 `/tmp/jobserver`。
- 同一 `Evaluate` 中不得将同一个包同时用于 `InstallBuild` 和 `InstallSysroot`；
  配方中也不得设置 `LD_LIBRARY_PATH` 来绕过构建依赖声明。
  这些规则由 `./vet` 中的 `installroles`、`nolibpath`、`writableinput` Analyzer 自动检查（`just vet`）。
