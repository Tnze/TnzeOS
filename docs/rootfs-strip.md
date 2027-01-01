# Rootfs 过滤、ELF Strip 与调试符号归档

本文定义最终 rootfs 的过滤、ELF strip 以及调试符号拆分归档方案。

## 目标

- 删除最终 rootfs 中运行期不需要的文件：头文件、man 手册、info/doc 文档、
  静态库、libtool `.la` 文件、pkg-config/cmake 等开发用文件。
- 剥离 ELF 可执行文件和共享库中的调试信息与符号表，减小最终镜像体积。
- 把被剥离的调试信息另外保存为标准 debuginfo ELF 文件，并打包归档，
  供 GDB 等工具进行动态调试。
- 不修改任何软件包的原始输出树；所有过滤和 strip 都在最终 rootfs 组装阶段
  完成，且可被包哈希与构建缓存正确追踪。

## 关键结论

### 不在 `Pkg` 阶段 strip 或过滤

一个包的输出目录同时承担两个角色：

- 通过 `InstallSysroot` 挂载到后续包的构建环境 `/sysroot`，提供头文件、
  静态库、未 strip 的库等编译期内容；
- 作为运行时依赖闭包的一部分，最终被 rootfs 镜像选取。

如果在 `Pkg.Evaluate` 中直接删除头文件、静态库，或者直接 strip 可执行文件：

- 依赖它的包无法继续编译或链接；
- 同一份输出无法同时满足构建期与运行期的不同需求；
- 修改过滤策略会改变所有包的构建计划哈希，导致全量重建；
- 原始调试信息一旦丢失，之后想生成 debug 归档只能重新编译；
- 包本身不应当知道最终系统采用哪种裁剪策略。

这与 [build-model.md](build-model.md) 中的方向一致：最终 rootfs 打包阶段再决定
保留哪些文件。

### 不采用"每包派生 stripped / symbols 版本"的方案

理论上可以为每个包定义多个 `build.Pkg` 变体，例如 `foo`、`foo-stripped`、
`foo-symbols`，分别输出完整内容、strip 后的运行时内容和符号信息。但这会对
最终 rootfs 的依赖图解析造成严重影响：

- 包的依赖关系由 `Evaluate` 中的 `InstallSysroot` 动态录制。若 `bar` 依赖
  `foo`，那么 rootfs 不仅需要把 `bar` 替换为 `bar-stripped`，还必须把所有
  指向 `foo` 的 `InstallSysroot` 边替换为 `foo-stripped`，否则原始 `foo`
  仍会通过运行时闭包被合并进 rootfs。
- 替换必须沿整个依赖图递归进行，并保持每个包原始身份、裁剪版本与符号版本
  之间的对应关系；compliance/SBOM 的 `PayloadPkg` 组件闭包也需要同步映射。
- 这种变体映射目前没有在 `Pkg`/`BuildContext` 中表达；简单地用一个包装包调用
  `InputPkg(base)` 无法传递 `base` 的运行时依赖，而调用
  `InstallSysroot(base)` 又会把未过滤的 `base` 重新带入运行时闭包。

因此当前不在包级派生 stripped/symbols 变体，而是把整个 rootfs 作为一次
派生操作。若未来确实需要 `libfoo` / `libfoo-dev` 之类的包级拆分，需要先
单独设计变体解析与依赖角色规则。

### 不在 executor 中隐式处理

executor 只负责依赖挂载、缓存和执行录制出的步骤，不应内置发行版裁剪策略。
在 executor 中统一 strip 会同样破坏构建期 sysroot，并使所有输出语义发生变化；
过滤逻辑应当是一个普通的包，以命令步骤的形式参与计划哈希。

## 方案：`RootfsPkg` 派生包

新增一个普通的 `build.Pkg`（实现位置例如 `pkgs/rootfs`，或 `pkgs/images` 旁），
表示"经过过滤和 strip 的最终 rootfs 视图"。

### 包定义示意

```go
type RootfsSpec struct {
	// 相对 rootfs 根目录的删除规则，按板级或镜像级配置。
	Remove []string

	Strip        bool
	ExtractDebug bool
}

type RootfsPkg struct {
	PkgName    string
	PkgVersion string

	// 板级 bundle 显式选取的目标包。
	Pkgs []build.Pkg

	Spec RootfsSpec

	// host 构建工具。
	Bash      build.Pkg
	CoreUtils build.Pkg
	FindUtils build.Pkg
	Gawk      build.Pkg
	Sed       build.Pkg
	Binutils  build.Pkg // 提供支持目标架构的 strip/objcopy

	// 可选：打包 debug 归档的压缩工具。
	Tar  build.Pkg
	Zstd build.Pkg
}
```

`RootfsPkg` 需要实现 `compliance.PayloadPkg`：

```go
func (r *RootfsPkg) Payloads() []build.Pkg { return r.Pkgs }
```

这样原始目标包的许可证组件仍会进入 rootfs 产物的组件闭包，不会因为经过
派生层而丢失 SBOM 信息。

### Evaluate 流程

1. `InstallBuild` 所有 host 工具。
2. 对每个选中的目标包调用 `InstallSysroot(pkg)`，由 executor 按现有规则计算
   运行时闭包并合并到构建容器的 `/sysroot`。
3. 将只读挂载的 `/sysroot` 复制到 `/output/rootfs`（例如 `cp -a /sysroot/.`），
   后续只在副本上操作。
4. 按 `RootfsSpec` 过滤文件。
5. 按 `RootfsSpec` 处理 ELF：提取调试信息到 debug 树，然后 strip 运行时副本。
6. 所有遍历和写入使用确定性顺序，过滤脚本或规则通过 `InputString` 写入，
   保证规则变化会影响计划哈希。

建议的输出布局：

```text
<output>/
  rootfs/                 最终 rootfs 文件树
  symbols/                debuginfo ELF 文件树（可选）
    usr/lib/debug/.build-id/ab/cdef....debug
```

### 镜像包必须通过 `InputPkg` 消费

镜像包不能在 `Evaluate` 中写 `InstallSysroot(rootfsPkg)`。原因是 executor 的
`collectRuntimePaths` 会沿 `InstallSysroot` 边递归展开：

```text
runtimeDepSet(rootfsPkg) = rootfsPkg + rootfsPkg 的所有 InstallSysroot 依赖
                         = rootfsPkg + 原始未过滤的目标包
```

这样原始目标包的完整输出会被再次合并进镜像的 `/sysroot`，过滤结果和 strip
效果都会被覆盖或补充回来。

镜像包应当改为通过 `InputPkg` 挂载已处理好的 rootfs 视图，例如：

```go
rootfs, err := ctx.InputPkg(r.Rootfs, "rootfs")
if err != nil {
	return err
}
// mkfs.erofs ... filepath.Join(rootfs, "rootfs")
```

`InputPkg` 只保证先构建并挂载对应输出，不会传播其运行时依赖闭包，正好满足
"使用 rootfs 视图本身，而不是其原始依赖" 的需求。

镜像包的 `Payloads()` 应返回该 `RootfsPkg`（它已通过 `InputPkg` 声明为依赖）。
FAT 启动分区只包含固件、内核、DTB 和 initramfs，通常不经过 rootfs 过滤；
initramfs 是否需要同一套过滤取决于其内容，可复用同一个 `RootfsPkg`。

## 过滤规则

过滤策略由板级/镜像级传入 `RootfsSpec.Remove`，不硬编码在通用包中。常见默认项：

- `/usr/include`
- `/usr/share/man`
- `/usr/share/info`
- `/usr/share/doc`
- `/usr/share/aclocal`
- `/usr/share/gtk-doc`
- `/usr/lib/pkgconfig`、`/usr/share/pkgconfig`
- `/usr/lib/cmake`
- `*.a`、`*.la`、`*.prl`
- 其他纯开发文件

需要注意的边界：

- `/usr/share/doc`、`/usr/share/licenses` 中可能包含必须随二进制分发的许可证
  文本。过滤前要与 legal-info / SBOM 机制对齐，确保许可证义务仍由 sidecar
  或其他保留路径满足。
- 不要简单删除所有未版本化的 `.so` 符号链接：部分程序通过
  `dlopen("libfoo.so")` 在运行期加载库，只有确认属于 dev 产物时才移除。
- 符号链接只检查链接自身，不跟随到目标文件；ELF 检测基于文件内容/ELF
  header，而不是文件扩展名。
- 删除文件后清理空目录；保留目录权限、符号链接和硬链接语义。
- 过滤规则、规则顺序以及 strip 工具版本都必须参与 `RootfsPkg` 的计划哈希：
  工具通过 `InstallBuild` 声明，规则通过 `InputString` 声明。

## ELF strip 与调试信息拆分

### 编译阶段需要保留调试信息

如果目标程序编译时没有生成 DWARF，split debug 只能得到有限的符号表。为了
支持动态调试，需要：

- 目标工具链在构建目标代码时启用 `-g`（至少需要行号时使用 `-g1` 或更强）；
- 避免软件包的 install 阶段自行 strip。例如 `ncurses` 已显式使用
  `--disable-stripping`，其他软件包也需要检查；
- 链接时生成 build-id，例如在目标工具链的 `LDFLAGS` 中加入
  `-Wl,--build-id=sha1`（或对应的 GNU/LLVM 写法）。没有 build-id 时 GDB
  无法按标准路径自动找到 debug 文件。

包缓存的原始输出保持未 strip 状态，开发时仍可直接使用
`${TARGET}/out/<name>-<version>-<hash>` 中的文件。

### 拆分流程

对 rootfs 中的每个普通 ELF 文件：

1. 识别 ELF 类型（`ET_EXEC`、`ET_DYN`、`ET_REL` 等）。
2. 读取 build-id；有 build-id 时按标准 build-id 路径保存 debug 文件：
   `usr/lib/debug/.build-id/<前2位hex>/<其余hex>.debug`。
3. 用 `objcopy --only-keep-debug` 生成只包含调试信息/符号表的 debuginfo ELF。
4. 对运行时副本执行 strip：
   - 可执行文件和共享库（`ET_EXEC` / `ET_DYN`）：`strip --strip-unneeded`；
   - 内核模块等可重定位文件（`ET_REL`）：`strip --strip-debug`，避免破坏
     重定位或加载所需符号；
   - 若保留 `.a` 静态库，只能使用 `strip --strip-debug`，保留链接所需的符号表。
5. 保留 `.note.gnu.build-id` 等必要 note section。
6. 没有 build-id 的旧 ELF 可以退回按目标路径镜像的 debug 文件布局，并用
   `objcopy --add-gnu-debuglink` 添加 debuglink；新构建的目标程序应统一启用
   build-id。

`objcopy --only-keep-debug` 产出的 debug ELF 不含可执行代码内容，只保留
section header、符号表与 DWARF 等调试数据，不能在目标上直接运行，是 GDB
加载符号的标准格式。

### 调试归档

建议把 debug 文件作为独立的旁路产物打包，不放进最终 rootfs：

```text
${TARGET}/out/debug-symbols-.../debug-symbols.tar.zst
```

归档内部使用标准的 `/usr/lib/debug` 布局。调试时解压到本地目录，并在 GDB 中
配置：

```text
(gdb) set debug-file-directory /path/to/debug-symbols/usr/lib/debug
```

目标设备空间允许时也可以解压到设备的 `/usr/lib/debug`。GDB 会通过二进制的
build-id 自动匹配对应的 `.debug` 文件。

内核调试单独处理：

- `KernelPkg` 输出中保留完整 `vmlinux`，可作为内核调试符号放入 debug 归档；
- 内核模块 `.ko` 在 rootfs 中 strip 的同时，按同样方式提取
  `.ko.debug` 放入归档。

debug 归档可以作为可选的根目标（与镜像一起提交给 executor），默认不加入
rootfs；调试构建时构建，量产时可以省略。

### 工具选择

执行 strip/objcopy 的工具运行在构建机上，但必须能处理目标架构的 ELF：

- 可以在 `pkgs/build/llvm.ClangPkg` 的 `BuildTargets` 中增加
  `llvm-objcopy` / `llvm-strip`，用同一套 host 工具处理所有目标架构；
- 也可以使用对应目标的交叉 binutils 提供的 strip/objcopy，但需要保证其
  BFD 目标支持目标架构。

strip 工具作为 `RootfsPkg` 的 `InstallBuild` 依赖进入构建根，其身份自动计入
`RootfsPkg` 的完整哈希；升级工具会正确使 rootfs 视图和镜像失效，而不会影响
普通软件包的缓存。

## 实现位置与后续工作

1. 新增 `RootfsPkg` 与 `RootfsSpec`，实现过滤、strip、debug 提取和
   `Payloads()`。
2. 调整镜像包（如 `images.EroFSImagePkg`、`images.Ext4ImagePkg` 等）：
   支持消费准备好的 rootfs 树，通过 `InputPkg` 挂载并使用其 `rootfs/`
   子目录生成镜像；保留现有直接接收 `Pkgs` 的构造方式或统一迁移。
3. 在板级 bundle（例如 `pkgs/bundles/rpi`）中把选中的目标包交给
   `RootfsPkg`，再把 rootfs 视图交给 rootfs 镜像包。
4. 增加可选的 debug 归档包，作为镜像之外的旁路产物。
5. 在目标工具链中加入 build-id 与 `-g` 配置，并检查各软件包 install 阶段的
   自行 strip 行为。
6. 增加测试：过滤后的路径确实不存在、ELF 已 strip 且仍可运行、debug 文件
   具有对应 build-id 且可被 GDB 查找、计划哈希随规则/工具变化、SBOM 与
   legal-info 校验仍通过。
