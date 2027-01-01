# 许可证管理与 SBOM

本文是 LICENSE 管理与 SBOM 生成功能的详细设计，对应已确认的概要设计。
相关文档：[registries.md](registries.md)（source bundle 与 metadata）、
[build-model.md](build-model.md)（`Pkg` / `BuildContext` 模型）。

## 1. 目标与非目标

目标：

- 许可证事实以**源码包本身**为第一来源：从已校验哈希的源码 tarball 自动收集
  许可证文件并识别 SPDX 表达式；LICENSE 文件缺失时才扫描源码兜底；
- source bundle（`-gen-bundle` 产物）带有每个源码包的许可证声明和许可证文件；
- 最终产物在旁侧生成 SBOM（首选 SPDX 2.3 JSON，后续可扩展 CycloneDX）和
  许可证文本目录；
- 缺失许可证在构建计划阶段按包失败：任何进入最终产物的组件都必须有已解析的
  许可证；未声明许可证的 prebuilt 只允许作为构建工具（`InstallBuild`）使用；
- 许可证信息不进包输出目录、不进 rootfs/镜像、不打包进 `bootstrap.tar.gz`，
  不影响现有 `FullDigest` 计算和构建缓存；
- 输出确定、可复现，不记录生成时间。

非目标：

- 不在仓库维护集中式包许可证清单（仅在自动判定有歧义的少数包旁提供
  override/hint）；
- 不做许可证合规性法律判断（不维护 allow/deny 策略）；
- 不把许可证或 SBOM 嵌入目标系统内容；
- 不实现漏洞扫描或 CVE 关联。

## 2. 概念与许可证来源

### 2.1 概念

- **Component（组件）**：携带许可证的上游软件单元。身份由
  `(Name, Version, SourceSHA3)` 确定（项目自有组件无源码哈希）。包含：
  - SPDX 许可证表达式（已解析结论）；
  - 许可证证据文件（原 tarball 内路径、内容哈希、大小、类别）；
  - 来源信息（源码文件名、URL、tarball SHA3，或项目自有标记）；
  - 解析方式（`license-file` / `reuse` / `source-scan` / `override`）。
- **Pkg（构建包）**：现有 `build.Pkg` 图节点。一个包可以显式声明自己的
  Component，也可以从源码输入/派生输入/打包内容继承组件；聚合包本身没有独立
  许可证。
- **Artifact（分发产物）**：最终给用户的构建目标（`bootstrap.tar.gz`、rootfs /
  文件系统镜像、source bundle 等）。其 SBOM 由组件闭包和许可证证据生成。
- **License Material**：许可证/声明文件原文，按内容哈希保存；source bundle
  内以人类可读路径存放，target 目录内以内容寻址缓存存放。

### 2.2 许可证来源分类

组件不一定都来自 `SourcePkg`：

1. **上游源码组件（主要来源）**：由 `source.SourcePkg` 从源码 tarball 自动生成。
   一个源码包通常对应一个上游组件；同一 tarball 被多个包使用（如 `linux`
   与 `linux-headers`）时是同一个组件。
2. **项目自有内容**：TnzeOS 配方中嵌入/生成的文件，例如
   `pkgs/bundles/rpi/config.txt`、`cmdline.txt`、`pkgs/bundles/fspack` 的测试文件、
   配方内的脚本与补丁。它们不是 `SourcePkg`，由对应包通过
   `compliance.ComponentPkg` 显式声明为项目组件（组件名 `tnzeos`，Apache-2.0，
   许可证文本取仓库根目录 `LICENSE`，嵌入工具内）。
3. **源码包内的额外组件**：某些 tarball 内部内嵌第三方代码（vendored）。
   默认由源码包主组件覆盖；需要单独列出时由配方显式追加组件声明
   （同样属于包旁声明，不是集中清单）。
4. **Prebuilt 组件**：`CategoryPrebuilt` 没有 `SourcePkg`。当前允许无许可证的
   prebuilt 仅作为构建工具使用；若它出现在产物 payload/内容闭包中则视为
   未解析许可证并失败。未来若引入带元数据的 prebuilt，可从 prebuilt 元数据
   获取组件，但仍不属于 `SourcePkg`。
5. **派生/聚合包**：`kernel-image`、`libgcc`、initramfs、文件系统镜像、
   bootstrap tarball 等没有独立许可证，它们的组件由源码输入、`InputPkg`
   派生输入和打包内容闭包聚合而来。例如 `libgcc` 的许可证来自其
   `InputPkg` 的 GCC 组件。

因此：**许可证事实的载体是 Component；大多数 Component 由 SourcePkg 自动生成，
但项目自有内容、额外组件声明和（未来的）prebuilt 元数据是另外的来源。**

### 2.3 禁止事项

- 不把任何许可证/SBOM 文件写进 `out/<name>-<version>-<digest>/` 包输出目录
  （包输出会被 `InstallBuild` / `InstallSysroot` / `InputPkg` 挂载，必须只包含
  包自身内容）；`cmd/bootstrap` 的 tarball 旁侧文件是导出阶段动作，见第 7 节；
- 不把许可证/SBOM 打包进 `bootstrap.tar.gz`，也不嵌入 rootfs/initramfs/镜像；
- 不在 SPDX 表达式无法自动判定时使用 `NOASSERTION` 蒙混过关，最终产物中所有
  组件都必须有确定的 SPDX 表达式（含 `LicenseRef-*`）。

## 3. 许可证提取与判定（`license` 包）

### 3.1 输入与时机

许可证解析以**源码 tarball 文件 + 其 SHA3-256 哈希**为输入，在宿主侧完成，
不需要 bwrap、不执行包内命令：

- `-gen-bundle` 生成 source bundle 时，对每个待打包 tarball 执行一次；
- `Download` 下载/校验 tarball 后执行（index 模式）；bundle v2 模式直接读取
  metadata 中已固化的结果并校验 `licenses/` 文件哈希；bundle v1 无许可证信息时
  回退到对 bundle 内 tarball 执行提取；
- 结果由 build 之外的 `compliance` 分析层在 executor 执行构建前解析，并
  附着到 `*pkgs/source.SourcePkg` 上；`./build` 目录不感知也不依赖 license。

tarball 读取使用 Go 流式解压（gzip、bzip2 标准库；xz、zstd 通过依赖或
必要的解压实现；格式范围与 `source.archiveExts` 保持一致），只读取候选文件，
不整体解压。

### 3.2 候选文件

遍历 tar 条目时按以下规则收集常规文件（路径需清理并拒绝 `..`）：

- 文件名（大小写不敏感）匹配：`LICENSE*`、`LICENCE*`、`COPYING*`、
  `NOTICE*`、`COPYRIGHT*`、`UNLICENSE*`、`PATENTS*`；
- REUSE 规范的 `LICENSES/*.txt`（文件名直接作为 SPDX ID 候选）；
- 默认范围：源码根目录下的上述文件、`LICENSES/`、`legal/`、`licenses/`，
  以及深度 ≤ 2 的许可证命名文件；
- 深层（深度 > 2）的许可证文件默认不收集；可通过配方的深度扫描选项或显式
  额外组件声明补充；
- 设置单文件大小上限（默认 2 MiB，超限时记录告警）和候选数量上限，防止极端
  tarball 拖慢生成；被截断/跳过的信息写入 evidence，便于审计。

`NOTICE*`、`COPYRIGHT*`、`AUTHORS*` 作为声明/版权材料保留，不单独用于判定
许可证表达式。

### 3.3 判定顺序

1. **存在许可证文件（`LICENSE*` / `COPYING*` / `LICENCE*` / `UNLICENSE*` /
   `LICENSES/*.txt`）时直接采用文件作为证据**：
   - `LICENSES/<id>.txt`：文件名得到 SPDX ID；
   - 其他许可证文件：与内置的许可证文本语料做规范化匹配（忽略行尾、空白差异、
     版权年份/人名占位）；SPDX ID / exception 合法性由内嵌的 SPDX license-list-data
     快照校验，文本匹配使用 licenseclassifier 的嵌入语料；
   - 自定义文本（不能匹配任何标准许可证）：生成
     `LicenseRef-<内容哈希前若干位>`，完整文本随许可证文件保留，SBOM 中通过
     `hasExtractedLicensingInfos` 输出全文；
   - 如果文件文本只能给出多个候选（典型是 GPL 的 `-only` / `-or-later`），
     或存在多个不同许可证文件无法确定 `AND` / `OR` 关系：允许做一次有界的
     元数据/源码头辅助检查（README、顶层元数据、少量源文件的
     `SPDX-License-Identifier`）；仍不能确定则标为**未解析**，不猜测。
2. **没有任何许可证文件时，才扫描源码兜底**：
   - 默认有界扫描：顶层 README/NOTICE、构建元数据文件（如 `pyproject.toml`、
     `setup.py`、`package.json`、`*.spec`、`meson.build`）以及有限数量的源码
     文件头部，提取 `SPDX-License-Identifier:`；
   - 深度扫描（可选）：扫描全部文本源码中的 SPDX 标识；扫描结果的一致性与
     覆盖率记入 evidence；
   - 若所有来源给出一致表达式则采用；否则未解析。
3. **包旁 override/hint（兜底）**：
   - 仅用于自动判定未解析或需要修正的个别源码包；写在对应配方获取源码的
     位置（例如 `Fetch` 返回的 `*source.SourcePkg` 上的可选 hint 字段或
     `FetchWithLicense` 形式），不在仓库维护全局许可证表；
   - 必须给出理由和最终 SPDX 表达式；若同时有同一源码的其他 hint 冲突则报错；
   - bundle 模式已有固化结果时以 bundle 为准，配方 hint 与之不一致时报错。

未解析状态用空表达式表示；最终生成 source bundle 或构建产物时不允许存在
未解析组件（见第 5 节）。

### 3.4 数据结构

```go
package license

type Component struct {
    Name       string      // 上游组件名（SourcePkg 为 PkgName，不带 -src）
    Version    string
    Expression string      // 已解析的 SPDX 表达式；空 = 未解析
    Source     SourceRef   // 项目自有组件为空
    Files      []File      // 许可证/声明文件的证据
    Method     Method      // license-file / reuse / source-scan / override
    Reason     string      // override 理由
}

type SourceRef struct {
    Filename string // dl 中的文件名
    URL      string // 上游 URL，可能为空
    SHA3     string // 源码 tarball 内容哈希，十六进制
}

type File struct {
    SourcePath string // tarball 内原始路径
    SHA3       string
    Size       int64
    Kind       FileKind // license / notice / copyright
}
```

`Component` 在内存、source bundle metadata、SBOM 中复用同一语义；`Expression`
必须通过 SPDX 表达式语法校验（允许 `LicenseRef-*`）。

### 3.5 存储与缓存

许可证材料存放在 `${TARGET}/meta/` 下（**不进入 `out/` 的包输出，也不参与
构建挂载**）：

```text
${TARGET}/
  meta/
    licenses/
      <tarball-sha3>/
        evidence.json        # 解析结果 + 文件列表（含原始路径/哈希/大小/方法）
        files/<source-path>  # 许可证文件原文（按路径组织便于人工查看）
```

- 缓存键为源码 tarball 的 SHA3；内容哈希与检测器版本一并记录在
  `evidence.json` 中（检测算法升级时按版本失效或重新生成）；
- 同一包源文件被多包使用时复用缓存；
- target 目录中的 `meta/` 从未被 executor 挂载进构建容器。

## 4. Source bundle v2

### 4.1 metadata.json

在现有 schema v1 基础上增加 `license` 字段并升到 `schema_version: 2`：

```json
{
    "schema_version": 2,
    "generated": "2026-12-23T00:00:00Z",
    "packages": [
        {
            "name": "bash",
            "version": "5.3",
            "filename": "bash-5.3.tar.gz",
            "url": "https://ftp.gnu.org/gnu/bash/bash-5.3.tar.gz",
            "hash": "<sha3-256>",
            "license": {
                "expression": "GPL-3.0-or-later",
                "method": "license-file",
                "files": [
                    {
                        "path": "licenses/bash-5.3/COPYING",
                        "source_path": "COPYING",
                        "hash": "<sha3-256>",
                        "size": 35147
                    }
                ]
            }
        }
    ]
}
```

- `expression` 是解析结果（含可能的 `LicenseRef-*`）；`method` 记录
  `license-file` / `reuse` / `source-scan` / `override`，`override` 时附带
  `reason`；
- `files[].path` 相对 bundle 目录，指向 bundle 内的许可证文件副本；
  `hash` 为 SHA3-256，消费时校验；
- 自定义许可证（`LicenseRef-*`）对应文件同样列入 `files`，文本随 bundle 提供。

### 4.2 目录布局

```text
<bundle>/
  metadata.json
  sbom.spdx.json                 # source bundle 的 SBOM
  <name>-<version>.tar.*
  licenses/
    <name>-<version>/
      <source-path>
```

`licenses/` 下的路径保持 tarball 内原始相对路径（清理后），同名包不同版本
各自独立目录。

### 4.3 生成流程（`GenerateBundle` + `compliance.EnrichBundle`）

`build/source` 的 `GenerateBundle` 保持原样，只产出基础 bundle 目录（
metadata schema v1 + tarball）。`cmd/internal/buildcmd` 在其后调用 build 之外的
`compliance` 层：

1. `compliance.CollectHints(targets...)` 通过图录制收集 `SourcePkg` 上的包旁
   hint；
2. `sourceManager.GenerateBundle(ctx, dir)` 生成基础 bundle；
3. `compliance.EnrichBundle(dir, cache, hints)` 对每个待打包源码包：
   - 校验 tarball 哈希；
   - 优先复用 `${TARGET}/meta/licenses/` 缓存，否则解析 tarball；应用 hint；
   - 未解析则失败并报告包名/版本、失败原因（缺失文件或歧义）；
   - 将许可证文件复制到 `<bundle>/licenses/<name>-<version>/<source-path>`，
     记录哈希与大小；
   - 写入 metadata 的 `license` 字段，schema 升为 2；
   - 生成 `<bundle>/sbom.spdx.json`（组件排序确定，不含时间戳）；
   - 将解析结果写入 `${TARGET}/meta/licenses/` 缓存。

`-gen-bundle` 之后正常构建时，compliance 分析层直接复用同一份缓存/tarball
解析结果。

### 4.4 消费流程（`WithBundle` / `Download` + compliance 分析）

`build/source` 的 `WithBundle` / `Download` 不做许可证相关处理：

- metadata 中未知的 `license` 字段会被 Go JSON 解析忽略，schema v2 bundle
  仍可直接传给 `WithBundle`；
- `Download` 只负责把 bundle 内 tarball 复制/校验到 `dl/`（原逻辑）；

许可证侧由 `compliance.Analyzer` 处理：

- bundle 模式：读取 `bundleDir/metadata.json` 的 `license` 记录，按
  `license.files[].hash` 校验 `licenses/` 文件，构造组件并附着到
  `SourcePkg.Component`，同时写入 `${TARGET}/meta/licenses/` 缓存；
- v1 bundle 没有 `license` 字段时，回退到对 `dl/` 中已由 Download 校验的
  tarball 执行本地提取（同 index 模式）；
- index 模式：从缓存或 `dl/` 中 tarball 解析许可证，附着到 `SourcePkg`；
- 失败统一包装为 `evaluate <pkg>-<version>: ...` 并在调用 executor 前返回。

## 5. 构建图中的归属与校验

### 5.1 可选接口

在 build 之外的 `compliance` 包定义可选接口，`./build` 目录不做任何改动：

```go
package compliance

// ComponentPkg 声明包自身携带的组件（项目自有内容、额外内嵌组件等）。
type ComponentPkg interface {
    Components() []license.Component
}

// PayloadPkg 声明包输出中合并/打包了哪些其他包的输出（用于聚合型包）。
type PayloadPkg interface {
    Payloads() []build.Pkg
}
```

- `pkgs/source.SourcePkg` 实现 `ComponentPkg`：返回其上游组件（`Name` 为
  `PkgName`，不带 `-src`；`Expression` 为空表示未解析）。
- `CategoryPrebuilt` 的包不实现 `ComponentPkg`；在组件闭包中产生一个未解析的
  占位组件（`Name=PkgName, Version=PkgVersion, Expression=""`），仅在它作为
  内容/派生输入被纳入产物时触发校验。
- `PayloadPkg` 用于通过 `InstallSysroot` 合并 sysroot 内容的聚合包（镜像、
  initramfs 等）以及显式声明 payload 的包；`InputPkg` / `WritableInputPkg`
  的派生输入本身已能递归归属，无需重复声明。
- 项目自有内容包（如 `BootFilesPkg` 的嵌入配置、`TestRootfsPkg`）通过
  `ComponentPkg` 返回 `license.ProjectComponent()`（组件 `tnzeos`，
  Apache-2.0，文本来自仓库 LICENSE，工具内嵌）。

### 5.2 组件闭包算法

对已解析包 `p` 定义：

```text
ownComponents(p) =
    Components()（若实现 ComponentPkg）
    ∪  ⋃_{d ∈ p 的 InputPkg / WritableInputPkg 依赖} contentComponents(d)

contentComponents(p) =
    ownComponents(p)
    ∪  ⋃_{q ∈ p.Payloads()（若实现 PayloadPkg）} installedComponents(q)

installedComponents(p) =
    contentComponents(p)
    ∪  ⋃_{d ∈ p 的 InstallSysroot 依赖} installedComponents(d)
```

最终产物（根目标）`a` 的组件集合：

```text
artifactComponents(a) =
    contentComponents(a)
    ∪  ⋃_{d ∈ a 的 InstallSysroot 依赖} installedComponents(d)
```

组件按 `(Name, Version, SourceSHA3)` 去重。说明：

- `InstallBuild` 依赖不参与上述闭包，构建工具不进入产物 SBOM；
- `InputPkg` 把依赖输出纳入当前包输出内容（源码 tarball、打包进 tarball 的
  包、boot files、libgcc 从 gcc 提取等），因此递归计入；
- `PayloadPkg` 用于输出合并了 `InstallSysroot` 内容的聚合包（镜像、initramfs、
  未来的 rootfs 组装包）；其 payload 的运行时依赖也随 sysroot 进入产物；
- `SourcePkg` 的 `contentComponents` 即其上游组件本身；
- 派生包无需手写许可证：例如 `libgcc` 通过 `InputPkg(gcc)` 归属到 `gcc`
  组件，`bootstrap.TarballPkg` 通过 `InputPkg` 每个 bundle 成员归属到所有
  打包组件。

### 5.3 校验时机与错误

`compliance.Analyzer` 在 build 之外用自己的录制 `build.BuildContext` 遍历
包图（不进入 build/exec），在调用 `executor.Build` **之前**完成校验；错误归因
到对应包的 `Evaluate`：

1. **源码组件检查**：录制某个包的 `Evaluate` 时，一旦声明依赖了
   `CategorySourceCode` 的包（`InputPkg`、`WritableInputPkg`、`InstallSysroot`
   任意方式），先解析其许可证组件；若 `Component.Expression` 为空则立即失败；
   `SourcePkg` 自身及显式 `ComponentPkg` 返回的组件同理。错误示例：
   `evaluate bash-5.3: component bash-5.3 has unresolved license: ...`
2. **产物内容检查**：递归解析依赖后计算根目标的 `installedComponents`
   （即 `artifactComponents`）；若其中任何组件未解析（包括无许可证 prebuilt
   占位组件），`Analyzer.Validate` 失败，不进入 executor。
3. **无组件声明的内容包**：`CategoryDefault` 包既没有自身/派生组件、也没有
   `PayloadPkg` 声明时，要求实现 `ComponentPkg` 返回项目/额外组件，否则报错；
   纯聚合器可返回空 `Payloads()`。
4. **Prebuilt 豁免**：无许可证的 prebuilt 作为 `InstallBuild` 构建工具使用时
   不检查许可证；其 `PrebuiltPkg.Evaluate` 只声明运行时依赖，不触发失败。
   构建过程中从 prebuilt 输出派生的工具包（例如 prebuilt bootstrap 的
   `libgcc`）同样允许作为构建环境使用；但 prebuilt 占位组件一旦出现在
   `PayloadPkg` 的 `content` 闭包或根产物的 `installed` 闭包中，就会在
   `Analyzer.resolve` 或 `Analyzer.Validate` 阶段失败（符合"产物必须完全来自
   有授权组件"）。
5. **根产物校验**：`Analyzer.Validate(roots...)` 严格校验根目标
   `installedComponents` 闭包，所有进入最终产物的组件必须已解析；构建工具
   和 prebuilt 派生工具不在此闭包中。
6. **Source bundle 生成**：`compliance.EnrichBundle` 要求全部源码包许可证
   已解析，否则拒绝生成（见 4.3）。

### 5.4 现有包需要实现的声明

| 包/位置 | 改动 |
|---|---|
| `pkgs/source.SourcePkg` | 增加 `Component` 字段与 hint API，实现 `compliance.ComponentPkg`；由 compliance 分析层在构建前填充组件 |
| `cmd/bootstrap.TarballPkg` | 通过 `InputPkg` 遍历 bundle 成员已自动归属；如实现 `PayloadPkg` 显式返回 `AllPkgs()` 亦可，内容一致 |
| `images.EroFSImagePkg`、`images.FATImagePkg`、ext4/f2fs/btrfs 镜像包、`images.InitramfsPkg` | 实现 `PayloadPkg`，返回构造函数传入的 `Pkgs` |
| `pkgs/bundles/rpi.BootFilesPkg` | 实现 `ComponentPkg` 返回 `license.ProjectComponent()`（嵌入 `config.txt`/`cmdline.txt`）；其 firmware/kernel/dtbs/initramfs 已通过 `InputPkg` 自动归属 |
| `pkgs/bundles/rpi` 的 `TargetPkgs.Firmware`（直接使用 SourcePkg） | 源码组件自动归属 |
| `pkgs/bundles/fspack.TestRootfsPkg` | 实现 `ComponentPkg` 返回 `license.ProjectComponent()`（手写 rootfs 测试内容） |
| `pkgs/bundles/base.hostBasePkg` | 实现 `PayloadPkg` 返回空列表（元包本身无输出，成员通过 `InstallSysroot` 提供） |
| `pkgs/build/linux` 的 kernel image/dtbs/modules | 源码组件自动归属（`InputPkg` SourcePkg / KernelPkg） |
| `pkgs/build/gnu/gcc.LibGCCPkg` | 通过 `InputPkg(GCC)` 自动归属到 gcc 组件 |
| prebuilt 包 | 不增加声明；作为构建工具允许无许可证 |

无其它许可证声明需要逐个 recipe 编写。

## 6. SBOM 模型与导出

### 6.1 内部模型

新增 `sbom` 包，定义与外部格式解耦的规范模型：

```go
package sbom

type Manifest struct {
    SchemaVersion int
    Artifact      Artifact
    Components    []Component
    Relationships []Relationship
}

type Artifact struct {
    Name       string
    Version    string
    Kind       string // bootstrap / filesystem-image / source-bundle / ...
    Digest     string // 产物 FullDigest（或 source bundle 的规范化摘要）
}

type Component struct {
    Name        string
    Version     string
    Expression  string // SPDX 表达式（含 LicenseRef-*）
    Source      license.SourceRef
    LicenseFiles []license.File
    Method      string
}

type Relationship struct {
    From, To string // 组件/产物 ID
    Type     string // DESCRIBES / CONTAINS / ...
}
```

- 组件、许可证文件、关系按确定顺序排序；不包含生成时间、绝对路径或随机值；
- 自定义 `LicenseRef-*` 的完整文本作为附带的提取许可证信息保存在模型中，
  由导出器写入标准字段；
- source bundle 也可生成 `Manifest`（组件为所有源码包，Artifact.Kind =
  `source-bundle`）。

### 6.2 SPDX 2.3 JSON

首选导出器 `sbom.WriteSPDX23JSON(io.Writer, *Manifest)`：

- 文档固定字段：`spdxVersion: "SPDX-2.3"`、`dataLicense: "CC0-1.0"`、
  `SPDXID: "SPDXRef-DOCUMENT"`；
- `name`：产物名（如 `bootstrap`、source bundle 名）；
- `documentNamespace`：由产物身份/摘要派生的确定性 URI（例如
  `https://github.com/Tnze/TnzeOS/spdx/<digest>`），不依赖时间；
- `creationInfo`：`created` 使用固定的确定性占位时间
  （如 `1970-01-01T00:00:00Z`，内部模型不保存时间），`creators` 使用固定
  工具标识，`licenseListVersion` 为内嵌 SPDX License List 数据版本；
- `packages`：
  - 产物本身一个 package（`SPDXID: SPDXRef-Artifact`，`downloadLocation:
    NOASSERTION`，`filesAnalyzed: false`）；
  - 每个组件一个 package：`name`、`versionInfo`、`SPDXID`（按组件名/版本/
    哈希确定化生成）、`downloadLocation`（源码 URL 或 `NOASSERTION`）、
    `licenseConcluded`、`licenseDeclared`（与结论一致；仅当来源本身是显式
    声明时区分）、`copyrightText: NOASSERTION`、`sourceInfo`（源码文件名+
    哈希+解析方法）；`filesAnalyzed: false`；
- `relationships`：文档 `DESCRIBES` 产物；产物 `CONTAINS` 每个组件；
- `hasExtractedLicensingInfos`：每个 `LicenseRef-*` 输出 `licenseId`、
  `name`（原文件名或包名）、`extractedText`（许可证全文）；
- 许可证文件路径、哈希等证据保存在 `licenses/` 旁侧目录并在组件
  `sourceInfo`/内部 Manifest 中可追溯；标准许可证全文不需要重复写入 SPDX。

### 6.3 CycloneDX 扩展

定义导出器接口：

```go
type Exporter interface {
    Write(w io.Writer, m *Manifest) error
}
```

SPDX 2.3 JSON 为默认实现；后续在同一内部模型上增加 CycloneDX 1.6 JSON
导出器（通过 CLI flag 选择），不改变许可证提取、组件归属与构建流程。

### 6.4 可复现性

- 内部模型和所有导出格式均不含生成时间、主机路径、随机 ID；
- SPDX 的必填时间字段使用固定值；文档 namespace、SPDXID 由内容摘要派生；
- 输入（组件、许可证文本、产物 FullDigest）相同则 SBOM 字节级一致。

## 7. 产物 legal-info 与导出流程

### 7.1 路径布局

合规信息不写入 `out/` 包输出目录，存放于独立命名空间：

```text
${TARGET}/
  legal/
    <name>-<version>-<fullDigest-hex>/
      sbom.spdx.json
      licenses/
        <component-name>-<component-version>/
          <source-path>
```

- 目录 key 使用根的 `FullDigest`；同一产物重复导出覆盖同一确定目录；
- `licenses/` 从 `${TARGET}/meta/licenses/<tarball-sha3>/files/` 复制对应组件
  的许可证/声明文件（按组件分目录，保留原路径）；
- 生成 legal-info 不修改产物输出目录、不改变 `FullDigest`、不触发重建；
- CLI 构建成功后打印产物路径和对应 legal-info 路径。

### 7.2 生成流程

1. `buildcmd` 调用 `executor.Build(ctx, targets...)` 成功；
2. `compliance.Analyzer.ExportLegalInfo(root, outputPath)`（内部通过
   `PackageInfo(root)` 取构建前已校验的组件闭包和许可证证言）生成
   legal-info；产物输出路径由现有 `executor.OutputPath(root)` 获取，不修改
   build/exec；
3. 对每个根目标：
   - 若为 source bundle（`-gen-bundle` 路径）已由 `GenerateBundle` 写入
     `sbom.spdx.json`；
   - 否则用 `artifactComponents` 构造 `sbom.Manifest`，写入
     `${TARGET}/legal/.../sbom.spdx.json`，并复制许可证文本到同目录
     `licenses/`；重新导出时整体替换目录，避免残留旧文件；
4. 许可证解析结果全部来自构建前已校验的 bundle/tarball/缓存，不再联网；
5. `buildcmd` 构建成功后打印产物输出路径及对应 legal-info 路径。

### 7.3 bootstrap 的特殊处理

- `bootstrap.tar.gz` 内容保持纯 `<name>-<version>` 包目录，不打包许可证和
  SBOM；
- `cmd/bootstrap.TarballPkg` 通过 `LegalSidecar()` 标记自己的输出目录是
  终端分发位置；`buildcmd` 在 legal-info 导出后调用
  `compliance.InstallLegalSidecar`，把 `sbom.spdx.json` 和 `licenses/`
  额外放到 `bootstrap.tar.gz` 同目录（覆盖旧的旁侧文件、保留 tarball 本身），
  便于分发时直接取用；这是终端产物导出动作，不是包构建输出内容；
- 下一轮 `bootstrap` 只需 tarball 中的包目录作为 prebuilt；不要求 prebuilt
  携带许可证元数据；无许可证 prebuilt 作为构建工具合法。

## 8. 模块与接口变更清单

| 模块 | 变更 |
|---|---|
| `license/`（新增） | `Component` / `SourceRef` / `File` 类型、SPDX 表达式校验、SPDX license/exception ID 静态数据（embed）与文本匹配语料、tarball 候选文件收集与解压读取、文本匹配/REUSE/源码扫描、`LicenseRef-*` 生成、证据缓存、`ProjectComponent()`、hint/override 合并 |
| `sbom/`（新增） | `Manifest` 内部模型、组件闭包辅助、`Exporter` 接口、SPDX 2.3 JSON 导出器（后续 CycloneDX） |

| `pkgs/images/*.go` | 镜像/initramfs 包实现 `PayloadPkg`（返回 `Pkgs`） |
| `pkgs/bundles/rpi/zero_w.go`、`pkgs/bundles/fspack/testrootfs.go` | 实现 `ComponentPkg` 返回 `ProjectComponent()` |
| `cmd/bootstrap/tarball.go` | 无需打包许可证/SBOM；导出阶段在 tarball 旁生成 SBOM/许可证旁侧文件 |
| `compliance/`（新增） | 图录制/遍历、`ComponentPkg`/`PayloadPkg` 接口、组件闭包与校验、`SourcePkg` 许可证解析、source bundle metadata v2 读取与 `EnrichBundle`、`CollectHints`/`CollectSourcePackages`、产物 legal-info 导出（`ExportLegalInfo`、`InstallLegalSidecar`）与 `ArtifactKindPkg`/`LegalSidecarPkg` 接口；不导入或修改 `build/exec` |
| `cmd/internal/buildcmd/run.go` | 在 `GenerateBundle` 后调用 `EnrichBundle`；在 `Download` 后、执行构建前调用 `Analyzer.Validate`；构建成功后调用 `ExportLegalInfo`，对实现 `LegalSidecarPkg` 的根产物调用 `InstallLegalSidecar`，并打印 out/legal 路径 |
| `registries/`、`index/` | 无需改动；上游 registry 的 license 提示仅未来可选参考，不参与本流程 |
| `docs/` | 新增本文；更新 `docs/registries.md` 中 SBOM/LICENSE 待定项 |

不变量：

- **`./build` 目录不做任何改动**：build、build/source、build/exec 均不导入
  `license`/`sbom`/`compliance`，也不感知许可证逻辑；
- `FullDigest` 不包含许可证/合规元数据；许可证解析和 legal-info 生成不会使
  已有 `out/` 缓存失效；
- 包输出目录布局不变；现有构建挂载不变；
- `bootstrap.tar.gz` 内容不增加文件。

## 9. 缓存、复现性与依赖

- 许可证提取缓存键：`tarball SHA3 + detector 版本`；缓存位于
  `${TARGET}/meta/licenses/`，不参与 `FullDigest`；
- source bundle v2 固化许可证结果和文件哈希；bundle 消费以 bundle 为准，
  算法改进不影响已发布 bundle；
- legal-info 的确定输入：根产物 `FullDigest` + 已解析组件 + 已提取许可证文件；
- target 目录锁与并发：`GenerateBundle`/`Download` 现有并发模型中，
  每个 tarball 的许可证解析按 tarball 哈希去重，避免同一源重复解析/写缓存
  竞态；
- 所有输出排序确定，不写当前时间；固定 SPDX `created` 值，namespace 由摘要
  派生。

## 10. 错误与边界情况

| 情况 | 行为 |
|---|---|
| tarball 有 LICENSE 文件且标准文本可识别 | 直接采用，记录 evidence 与文件 |
| 有 LICENSE 文件但为非标准/自定义文本 | `LicenseRef-<hash>`，全文随附 |
| 多个许可证文件 / 歧义（`-only` vs `-or-later`、`AND` vs `OR`） | 先做有界元数据/源码头辅助；仍不确定则未解析，需包旁 override |
| 无许可证文件，源码扫描得到一致的 SPDX 标识 | 采用 `source-scan` 结果 |
| 无许可证文件，扫描无结果或冲突 | 未解析；生成 bundle/产物及相关包 `Evaluate` 失败 |
| 源码包被包使用但组件未解析 | 该包 `Evaluate` 失败（含包名、源码文件名、原因） |
| prebuilt 无许可证且仅 `InstallBuild` | 允许（构建工具） |
| prebuilt 出现在产物 payload/sysroot 内容闭包 | 校验失败（未授权内容不可进入产物） |
| bundle v2 license 文件缺失或哈希不符 | compliance 分析层校验失败（abort before build） |
| bundle v1 无 license | 回退从 bundle 内 tarball 自动提取，仍无法解析则在 `Evaluate` 失败 |
| SPDX 表达式非法 | 解析/生成阶段报错（不静默接受） |
| 深层内嵌许可证未收集 | 默认有界范围；通过包旁额外组件或深度扫描补充；不静默扩大扫描 |
| 根目标没有组件（空聚合体如空 initramfs） | 允许空组件列表，但实现 `PayloadPkg` 标记聚合包；文档本身可无组件 |

## 11. 测试

- `license` 单元测试：tar.gz/xz/bz2/zst 读取、路径清理、顶层/常见目录
  候选、REUSE `LICENSES/*.txt`、标准许可证文本匹配、自定义 LicenseRef、
  多文件歧义、源码扫描兜底、大小/数量上限、缓存键与 detector 版本；
- bundle v2 往返：`compliance.EnrichBundle` 生成 metadata v2 + `licenses/` +
  `sbom.spdx.json`；bundle v2 消费校验与篡改检测；v1 bundle 回退；无许可证
  tarball 生成失败；
- compliance 校验：未解析源码组件导致包 `Evaluate` 失败；无许可证 prebuilt
  作为 `InstallBuild` 成功、作为 payload/镜像内容失败；无组件声明的生成内容
  包失败；镜像/initramfs `PayloadPkg` 闭包包含运行时依赖；
- SBOM 测试：内部模型确定性排序；SPDX 2.3 JSON golden 测试（无时间、
  LicenseRef 全文、关系/包字段、namespace 确定）；同输入多次输出逐字节一致；
  CycloneDX 接口占位测试；
- 现有 bootstrap 流程回归：`bootstrap.tar.gz` 文件列表与包内容不变；
  SourcePkg 新增字段不改变 `FullDigest`/复用缓存；`cmd/bootstrap` 导出旁侧
  SBOM/许可证文件到 tarball 同目录；
- 端到端：`go run ./cmd/bootstrap -gen-bundle <dir>` 生成的 bundle 带许可证
  声明/文件/SBOM；用 bundle 构建的产物在 `${TARGET}/legal/` 下生成对应
  SBOM 与许可证文本。

## 12. 实施分期与迁移

1. **阶段一：`license` + source bundle v2**
   - 实现许可证提取/判定、SPDX 数据、缓存；
   - `compliance.EnrichBundle` 对 `GenerateBundle` 产物后处理为 metadata v2 +
     `licenses/` + source SBOM；`cmd/internal/buildcmd` 接线；不修改 `build`；
   - `-gen-bundle` 产出带 LICENSE 的 bundle 与 source SBOM。
2. **阶段二：构建图归属与校验**
   - `compliance` 图录制/闭包/校验、`SourcePkg` 组件解析与附着；
   - 聚合/派生包实现声明（镜像、initramfs、BootFiles、TestRootfs 等）；
   - 无许可证失败策略在 executor 之前生效。
3. **阶段三：SBOM 与 legal-info 导出**
   - `sbom` 内部模型与 SPDX 2.3 JSON；
   - `buildcmd` 生成 `${TARGET}/legal/`；bootstrap 导出旁侧文件；
   - 测试与文档同步。
4. **阶段四（后续）**：CycloneDX 导出、registry license 提示、许可证策略检查、
   与安全公告/CVE 关联。

迁移与兼容：

- 旧 source bundle v1 仍可读取；无 license 时回退本地提取，提取不出则按新
  策略失败；
- 旧 prebuilt 集合继续可用，只要仅作为构建工具使用；
- 现有 `out/` 构建缓存不必失效；先前的 bootstrap 产物路径保持不变，仅新增
  旁侧 legal-info；
- 检测器算法升级通过 detector 版本控制缓存/重生成，不改变已发布 bundle 的
  固化结果。
