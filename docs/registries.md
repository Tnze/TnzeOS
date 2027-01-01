# Registries、Index 与 Sources Bundle：软件包源码的注册、下载与版本管理

本文档描述源码 tarball 的自动下载与版本管理方案。核心思路是**Registry
负责上游适配，Index 负责全量目录，SourceManager 负责版本选择与下载**，
Sources Bundle 则是"选定集合"的固化产物。分四层：

- **Registry 层（上游适配）**：适配各类上游（GNU、GitHub Releases、
  自定义站点），负责"发现"——抓取上游有哪些包、哪些版本、下载地址、
  校验和等元信息。Registry 实现本质上是对上游 Release 服务器访问的
  抽象：`registries` 包只是**纯接口库**（接口 + 构造函数 + 规范化
  类型），不持有任何全局实例；实例的创建与网络参数（镜像、凭据、
  代理等）的装配全部收在 `cmd/index` 工具里，`Discover` 时经参数显式
  传入；
- **Index 层（全量目录）**：独立工具基于 Registry 实现访问上游，把所有
  registry 的数据**合并成单一全量 index**（每个包的所有版本 + URL/hash）。
  index 是发布产物，钉住 index 即钉住"可选集合"；
- **Sources Bundle 层（选定集合的固化）**：用户通过 index 选定版本后，
  生成一个**固定的软件包集合**（一个目录：metadata 元数据 + 源码
  tarball）。bundle 一旦确定，整个可用的软件包集合就定死了；分发时
  手动打包、下载后手动解压，框架不管；
- **SourceManager 层（消费）**：有两种模式——**bundle 模式**（读 bundle
  目录，版本已定死）与 **index 模式**（读 index，按依赖图自动选择
  最新版）。两种模式下 SourceManager 都**不知道某个包来自哪个
  registry**，即"不感知 Registry"。

```mermaid
graph TD
    A[上游: GNU / GitHub / 其他站点] -->|Registry 实现抓取| B[registries 纯接口库]
    B -->|cmd/index 构造实例 + 装配网络参数| C[index.json 单一全量目录]
    C -->|发布到 GitHub Releases| D[用户 / CI 下载到本地]
    D --> E[SourceManager]
    E -->|bundle 模式: 版本定死| F[dl/ 缓存 → 解压构建]
    E -->|index 模式: 自动选最新| F
    E -.->|cmd 入口按 flag 触发| G[sources bundle 目录]
    G -.->|手动打包后分发| D
```

## 背景

现状（`build/source/source.go`）：

- `SourceManager.Fetch(name)` 只扫描 `${TARGET}/dl` 目录，找不到就报错，
  没有下载能力；
- 版本从文件名反推（`strings.TrimPrefix`），没有声明式的"包名 → 版本/URL"
  信息，构建结果依赖用户手动把 tarball 放进 `dl/`；
- 前缀扫描在 `dl/` 中同一包多版本并存时有歧义（实测已有
  `util-linux-2.42.tar.xz` 与 `util-linux-2.42.4.tar.xz` 共存），
  按 `os.ReadDir` 字典序可能取到旧版；
- 没有任何机制知道上游有哪些版本、是否有新版本。

## 已裁决的关键决策

| # | 决策 | 说明 |
|---|------|------|
| 1 | Registry 接口：创建时不指定条目；GNU 自动枚举目录，GitHub 用 `Add` 手动添加 | 见下文"软件包列表" |
| 2 | **Registry 实例不是全局变量**：`registries` 是纯接口库（接口 + 构造函数），实例的创建与网络参数装配收在 `cmd/index` | SourceManager 只认 index 数据格式，永不与 Registry 接口交互 |
| 3 | **单一全量 index**，取代"每 registry 一份快照" | 合并由 index 工具完成，消费方只见一份目录 |
| 4 | index 与 bundle metadata 是**两个独立产物** | index = "上游有什么"；bundle metadata = "选定了什么" |
| 5 | SourceManager 双模式：bundle 模式（定死）/ index 模式（自动选最新） | 两种模式都不感知 Registry |
| 6 | 可复现性：bundle 模式靠 metadata 锁版本；index 模式靠钉住 index 发布产物 | 不需要额外 lock 文件 |
| 7 | 包集合由构建图自动记录，`Fetch` 不需要专门"发现模式" | 返回的实例不要求磁盘上已有 tarball |
| 8 | 多版本实例模型：`FetchVersion(name, ver)` 显式选择；tarball 按 (name, version) 全局去重 | 见"多版本与实例"一节 |
| 9 | bundle metadata 的 `packages` 用 **JSON array**（`name` 移入对象内部），不用 object key | 杜绝 key 重复/歧义问题 |
| 10 | bundle 形态 = **目录**（metadata + 源码包们）；分发时手动打包、下载后手动解压，**框架不管下载/打包/解包** | 见"bundle 形态与分发" |
| 11 | bundle 构建/下载由 **cmd 入口按 flag 触发**，插在 root build.Pkg 构造与 Evaluate 之间 | 见"入口流程" |
| 12 | 拼写：文件夹/包名 `registries`，标识符 `Registry`/`Registry*` | — |
| 13 | 网络参数是**各实现自定义的构造选项**（如 `NewGNU(opt, ...)`），在 `cmd/index` 装配，不设统一的 `NetConfig` 结构体 | 各上游参数不同，强行统一反而失真 |

## Registry 层：上游适配

### 包结构

```
registries/
  registry.go        // Registry 接口、规范化类型（纯库，无全局实例）
  gnu.go             // GNU 实现：NewGNU(...) + Discover（自动枚举目录）
  github.go          // GitHub Releases 实现：NewGitHub(...) + Add(...) + Discover
  kernelorg.go       // kernel.org 实现：镜像目录 + git.kernel.org cgit snapshot
cmd/index/main.go    // index 生成工具：构造实例、Add 仓库、装配网络参数、合并 → index.json
```

`registries` 本体是**纯接口库**：只定义接口、构造函数和规范化类型，
不 import 项目内任何包，不持有任何全局实例，也不知道具体有哪些软件
包。

### 核心接口（`registries/registry.go`）

Registry 的职责是**发现 + 规范化**：查询上游，返回规范化的包/版本列表。
接口只负责"抓取"，**不关心包列表从哪来**——GNU 自动枚举目录，
GitHub 由调用方 `Add` 添加（见下文"软件包列表"）：

```
type Registry interface {
	Name() string // 唯一，用于日志/去重

	// Discover 查询上游，返回该源的全部软件包信息。
	Discover(ctx context.Context) ([]Package, error)
}
```

**创建 Registry 时不需要指定包列表**——Registry 概念上只是一个上游
软件源，对下游来说是一个软件包源代码的集合。各实现如何确定"有哪些
包"随上游能力而定：

| 实现 | 包列表来源 |
|------|------------|
| GNU | `Discover` 直接抓 `https://ftp.gnu.org/gnu/` 目录枚举所有包，**无需任何声明** |
| GitHub | 实例创建后通过 `Add(name, owner/repo)` 手动添加（GitHub 没有"列出所有 releases"的统一端点） |
| kernel.org | 镜像目录通过 `AddDir` 声明路径/文件名前缀，版本目录可配置子目录正则；`git.kernel.org` 仓库通过 `AddGit` 声明仓库路径，从 `refs/tags` 页面自动提取 snapshot 链接 |
| 后续 | 按上游能力选择：能枚举就枚举，不能就 `Add` |

各实现通过**构造函数**创建实例，网络参数（镜像地址、API 凭据、代理、
超时等）因上游而异，就作为各实现自己的构造选项，不设统一结构体：

```go
// registries/gnu.go —— GNU 镜像站选项
func NewGNU(opt GNUOption) *GNU

// registries/github.go —— GitHub Releases 选项
func NewGitHub(opt GitHubOption) *GitHub
// 实例创建后手动添加仓库
func (g *GitHub) Add(name, ownerRepo string)
```

选项内容随实现自定（如 GNU 的镜像地址、GitHub 的 token/代理），公共
部分（代理、超时、UA）可提为共享的 `HTTPClient` 辅助，由各实现的
`http.Client` 装配复用。默认上游地址由实现自己定义，选项仅用于覆盖。

> 注意：接口**不再有 `Save`/`Load`**，也**不再有全局实例与注册表**。
> 原先"每 registry 一份自定义 JSON 快照"的设定已被**单一全量 index**
> 取代（决策 #3）：磁盘上的统一格式只有一份 `index.json`，由各 registry
> 的 `Discover` 结果合并而成。实例只在 `cmd/index` 工具里存在——
> SourceManager 只消费 index.json / bundle metadata 数据文件，永不与
> Registry 接口交互。

`Package`/`Version` 是**规范化的查询结果类型**，也是 index 的内存形态；
各实现负责把上游数据（GNU 目录列表、GitHub API 响应等）组装成它们：

```go
type Package struct {
	Name     string   // 权威标识 = Fetch 名（见"名称映射"）
	Versions []Version
}

type Version struct {
	Version string
	URL     string // tarball 下载地址
	Hash    string // 可选：上游校验和
	Sig     string // 可选：签名（上游支持时）
}
```

每个实现文件（`gnu.go`、`github.go`、…）自行定义从上游抓取数据并组装
规范化类型的逻辑；**磁盘格式只有一份 `index.json`**，由 index 工具统
一定义（见下文）。

### 软件包列表：GNU 自动枚举，GitHub 手动添加

**GNU Registry**：`Discover` 直接抓 `https://ftp.gnu.org/gnu/` 目录，
枚举所有子目录即为全部包，每个子目录内正则匹配 `<pkg>-<version>.tar.*`
拼出下载 URL。**无需任何声明或配置**——上游本身就是完整目录。

**GitHub Registry**：GitHub 没有"列出所有 releases"的统一端点，因此
实例创建后通过 `Add(name, ownerRepo)` 手动添加仓库：

```go
// cmd/index 内部
gh := registries.NewGitHub(opt)
gh.Add("cmake", "Kitware/CMake")
gh.Add("llvm-project", "llvm/llvm-project")
// ...
pkgs, err := gh.Discover(ctx)
```

`name` 是它服务的 Fetch 名，`ownerRepo` 是 GitHub 仓库路径。`Discover`
遍历已添加的仓库，逐个 `GET /repos/<owner>/<repo>/releases`。

新增软件包时，GNU 包自动被枚举到；GitHub 包在 `cmd/index` 里加一行
`gh.Add(...)` 即可。

### 名称映射：Fetch 名是权威标识

构建图通过 `Fetch(name)` 请求源码，`name` 就是**包的权威标识**。因此：

- 添加包时**必须带上它服务的 Fetch 名**（如
  `gh.Add("cmake", "Kitware/CMake")` 中的 `"cmake"`），index
  合并后 `Package.Name` 即该 Fetch 名；
- index 中**每个 Fetch 名唯一**（一个名字只对应一个包）；若两个 registry
  登记了同名 Fetch 名，合并时报错（见待定问题）；
- 大小写以 Fetch 名为准：`Fetch("Python")` 的包在 index 里就叫
  `Python`（tarball 文件名前缀也是 `Python-`），不强行归一为小写。

### 各实现要点

| 文件 | 做法 |
|------|------|
| `gnu.go` | `NewGNU(opt)` 构造（选项含镜像地址，默认 `https://ftp.gnu.org/`）；`Discover` 直接抓 `/gnu/` 目录枚举所有包，每个子目录内正则匹配 `<pkg>-<version>.tar.*`，拼出下载 URL；GNU 的 `.sig` 签名文件一并记录（可选） |
| `github.go` | `NewGitHub(opt)` 构造（选项含 API 基址，默认 `https://api.github.com/`；token 用于提高 API 限额）；实例创建后 `Add(name, ownerRepo)` 手动添加仓库；`Discover` 遍历已添加仓库，`GET /repos/<owner>/<repo>/releases`，从 assets 里挑 `.tar.gz/.tar.xz` 取 URL |
| `kernelorg.go` | `NewKernelOrg(opt)` 构造（选项含镜像站与 cgit 基址，默认 `https://mirrors.edge.kernel.org/` 与 `https://git.kernel.org/`）；`AddDir(KernelOrgDir{Name, Path, Prefix, Subdirs})` 声明镜像目录包（如 `btrfs-utils`、`e2fsprogs`、`util-linux`、`linux`），`AddGit(name, repoPath)` 声明 cgit 仓库（如 `erofs-utils`、`f2fs-tools`）；`Discover` 解析目录页/cgit `refs/tags`，同版本有多个压缩格式时优先 `.tar.xz`，并关联 `.sig`/`.sign` |
| 后续 | 每类站点加一个文件，同样暴露 `NewXxx(opt)` 构造函数；GNU/GitHub/kernel.org 只是初始示例，按上游需要任意扩展（python.org 等） |

### Index 生成与发布：`cmd/index` + GitHub Actions

```
go run ./cmd/index                  # 抓所有 registry，合并写出 index.json
go run ./cmd/index -out dir         # 输出目录
go run ./cmd/index -gnu-mirror ...  # 覆盖 GNU 上游地址（构造选项）
go run ./cmd/index -kernel-mirror ... -git-kernel ... # 覆盖 kernel.org 镜像/cgit 地址
```

流程：构造各 registry 实例（网络参数来自 flag/环境变量，如
`-github-token` 默认读 `GITHUB_TOKEN`、`-timeout`、`-gnu-mirror`）→
GitHub 实例 `Add` 各仓库 → 并发执行各 registry 的 `Discover(ctx)` →
合并为单一 `[]Package`（按 Fetch 名去重，冲突报错）→ 序列化为统一
`index.json`。网络参数只在入口装配一次，各实例共享。

`.github/workflows/index.yml`：

- **触发**：定时（如每周）+ 手动 `workflow_dispatch` +
  `paths: registries/**` 变更。
- **步骤**：checkout → setup-go → `go run ./cmd/index` → 上传
  `index.json` 到 Release assets。
- **Release tag 策略**：待定，候选方案：
  - 滚动 tag `index-latest`：消费方无脑下载 latest，最简单；
  - 日期 tag（`index-20261223`）：可复现，钉住它即钉住可选集合；
  - 倾向：两者并行发布，消费方默认用 latest，可指定日期 tag。
- 抓公开上游不需要 token；GitHub API 限额用 Actions 自动提供的
  `GITHUB_TOKEN`。

### Registry 的职责边界

- Registry 只负责**发现 + 规范化**，不下载、不选版本；
- **SourceManager 不依赖 Registry**：不 import `registries` 包、不知道
  某包来自哪个上游；它只消费 index.json 或 bundle metadata 这两种
  **数据文件**；
- index.json 是发布产物（GitHub Releases），不入库；消费方下载到本地
  后按路径引用。

## Index：单一全量目录

### 定义

index 是**所有 registry 数据的合并视图**：回答"上游现在有什么"。它是
发布产物，本身**不锁定版本**——锁定由 bundle metadata（bundle 模式）或
"钉住某个 index 发布产物"（index 模式）承担。

### 格式（统一，由核心包定义，与 registry 实现无关）

`packages` 用 **JSON array**，`name` 是数组元素的一个字段而非 object
key——这样天然不存在 key 重复/转义问题，也便于按 name 查找：

```json
{
	"schema_version": 1,
	"generated": "2026-12-23T00:00:00Z",
	"packages": [
		{
			"name": "bash",
			"versions": [
				{
					"version": "5.3",
					"url": "https://ftp.gnu.org/gnu/bash/bash-5.3.tar.gz",
					"hash": "<上游校验和，可选>"
				},
				{
					"version": "5.2",
					"url": "https://ftp.gnu.org/gnu/bash/bash-5.2.tar.gz"
				}
			]
		},
		{
			"name": "glibc",
			"versions": [
				{
					"version": "2.40",
					"url": "https://ftp.gnu.org/gnu/glibc/glibc-2.40.tar.xz"
				}
			]
		}
	]
}
```

- 同一软件包的多个版本在 `versions` 数组里并列——**index 天然支持
  同名多版本**（host/target 需要不同版本时，两个版本都在目录里）；
- `hash` 是上游声明的校验和，**可选**，可能缺失；
- 不记录 registry 名、sig 等实现细节，只记录"文件级"事实。

### 与 bundle metadata 的关系

| | index | bundle metadata |
|---|---|---|
| 回答的问题 | 上游有什么 | 选定了什么 |
| 版本 | 所有可用版本 | 单一选定版本 |
| 生成方式 | index 工具抓上游合并 | bundle 工具按 index 选版本后固化 |
| 锁定职责 | 不锁定（钉住发布产物 = 钉住可选集合） | 锁定（构建只读它） |
| 消费方 | SourceManager（index 模式）、bundle 工具、更新检查 | SourceManager（bundle 模式） |

## Sources Bundle 层：选定集合的固化

### 定义

把当前构建所需的全部软件包 tarball 统一管理为一个**软件包集合**
（sources bundle）：

- **形态**：一个**目录**，内含 metadata 元数据文件 + 所有源码 tarball；
- **分发**：需要分发时**手动打包**（如 tar.zst），消费方**手动解压**到
  target 指定位置；**框架本身不管下载、打包、解包**，只认解压后的
  目录路径。

bundle 是**用户选定的版本集合的固化**：一旦发布/确定，里面有哪些包、
每个包是什么版本、对应哪个文件，就全部定死了。后续构建只依赖这个集合，
不再回溯上游。

源码 tarball 与目标架构无关（架构差异在编译配置而非源码本身），因此
**一个 bundle 可服务所有 `-arch`**，无需按架构分别出 bundle。

### metadata 格式（统一，与 registry 实现无关）

`packages` 同样用 **JSON array**，`name` 移入对象内部：

```json
{
	"schema_version": 1,
	"generated": "2026-12-23T00:00:00Z",
	"packages": [
		{
			"name": "bash",
			"version": "5.3",
			"filename": "bash-5.3.tar.gz",
			"url": "https://ftp.gnu.org/gnu/bash/bash-5.3.tar.gz",
			"hash": "<sha3-256 实测>"
		},
		{
			"name": "util-linux",
			"version": "2.42.4",
			"filename": "util-linux-2.42.4.tar.xz",
			"url": "https://cdn.kernel.org/pub/linux/utils/util-linux/v2.42/util-linux-2.42.4.tar.xz",
			"hash": "<sha3-256 实测>"
		},
		{
			"name": "util-linux",
			"version": "2.38",
			"filename": "util-linux-2.38.tar.xz",
			"url": "https://cdn.kernel.org/pub/linux/utils/util-linux/v2.38/util-linux-2.38.tar.xz",
			"hash": "<sha3-256 实测>"
		}
	]
}
```

- 同一软件包的不同版本是**多条记录**（如上例 `util-linux` 两个版本），
  实例身份 = `(name, version)`；
- `filename` 是 bundle 内（也是 `dl/` 缓存中）的标准文件名；
- `hash` 是**实测**哈希（生成 bundle 时下载后计算），因此 metadata 存在
  即保证校验基准存在，SourceManager 校验是强制的而非可选的；
- `url` 让"只有 metadata"的 bundle 也能驱动自动下载；
- `schema_version` 2 起每个 package 记录增加 `license` 字段，bundle 目录内
  增加 `licenses/` 与 `sbom.spdx.json`，详见 [licensing-sbom.md](licensing-sbom.md)。

### 包集合的确定：由构建图自动记录

bundle 应该包含哪些包，**不是**由 bundle 工具或任何静态清单独立推导
的，而是**构建图自己推导出来的**：

- `pkgs/bundles/bootstrap.FromSource` 构建 root bundle 时，每个 `pkgs/build/*` 的
  `FromSource` 都会调用 `sourceManager.Fetch(name)`。也就是说，
  "构建图构建期间"天然就是"收集全部软件包集合"的过程；
- `Fetch` 不需要专门的"发现模式"：它正常返回一个代表源码 tarball 的
  `*source.SourcePkg`，只是**不要求该实例此刻对应磁盘上已存在的
  tarball**——只要 `Evaluate` 执行前 tarball 就位即可。`Fetch` 内部把
  每个请求过的 `(name, version)` 实例记入待下载列表（按实例去重，见
  "多版本与实例"）；
- root bundle 构造完成后，`SourceManager` 里的这个列表就是权威包集合
  ——与构建系统真正需要的集合完全一致，无需人工维护第二份清单。

> 前提：bundle 工具构造 root bundle 需要完整的 `${TARGET}/prebuilts`
> 集合（`FromSource` 的第一个参数，内部还依赖 `SelectToolchain`/
> `FillDeps` 解析 prebuilt 工具链）。图构造是纯内存操作、不执行任何
> 构建，但无 prebuilts 的机器上无法枚举包名。

> 注意：该列表只覆盖 `FromSource` 图可达的包。`pkgs/prebuilt` 等
> 不经 `FromSource` 的包不会进入集合——这是正确的，它们本来就不需要
> 源码 tarball。

### 生成 bundle 时的版本解析与下载

图建完、拿到待下载列表后，由 main（或 bundle 工具）驱动下载：

1. **版本解析**：对列表中每个实例 `(name, version)`：
   - 显式指定了版本的（`FetchVersion`）→ 直接使用；
   - 未指定版本的（`Fetch`）→ 在 index 中按策略选定（默认最新，或沿用
     上一版 bundle 只升级指定包，见待定问题）；
2. **查询下载信息**：用选定的 `(name, version)` 在 index 中查 URL、
   校验和等元信息；
3. **下载与实测哈希**：下载 tarball 到 bundle 目录，计算实测哈希
   （SHA3-256），写入 metadata；若 index 中该版本有上游校验和，
   **先比对再实测**，不一致即失败（防止损坏/被篡改的 tarball 被固化
   为"实测基准"）。

下载完成后，同一个 root bundle 的 `Evaluate` 照常进行——此时所有
`SourcePkg` 引用的 tarball 都已在 `dl/` 就位。

### 生成与分发

- **生成**：bundle 生成依赖构建图（包集合来自 `Fetch` 记录），因此
  **触发点在 `./cmd/` 入口**，代码插在 root build.Pkg 构造与
  `Evaluate` 之间，按 flag 判断是否执行（见"入口流程"）；公共逻辑
  （版本解析、下载、写 metadata）可提取为共享包供入口调用；
- **分发**：bundle 目录**手动打包**后走 GitHub Releases（或独立
  Release）；tag 策略与 index 一致（待定问题）；消费方手动解压到
  target 指定位置；
- **版本选择**：用户/维护者通过入口 flag 决定每个包用哪个版本（例如
  默认取 index 中最新，或沿用上一版 bundle 的版本只升级指定包，见
  待定问题）。包集合本身由构建图自动确定，版本选择只影响"每个包用
  哪一版"。

### 版本锁定职责

原设计中的"锁文件"（类似 Cargo.lock）的职责——**固定版本集合**——由
两种机制分别承担，**不需要额外的 lock 文件**：

- **bundle 模式**：bundle metadata 就是"最终选定的版本清单"，构建系统
  只读它；"升级某个包"= 用 bundle 工具重新生成 bundle；
- **index 模式**：可复现性靠**钉住 index 发布产物**（如日期 tag 的
  `index.json`）实现——"index 范围内的最新"由所选 index 决定，钉住
  index 即钉住每次构建的可选集合与选择结果。

### SBOM 与许可证管理

metadata 是 SBOM（软件物料清单）和许可证管理的基础：

- **LICENSE 自动管理**：从已校验的源码 tarball 自动收集许可证文件并识别
  SPDX 表达式（LICENSE 文件优先，缺失时扫描源码兜底），随 bundle 写入
  metadata `license` 字段与 `licenses/` 目录；bundle 自身也生成
  `sbom.spdx.json`；
- **物料清单生成**：基于内部 SBOM 模型导出 SPDX 2.3 JSON（后续可扩展
  CycloneDX）；
- **统一审计**：所有软件包版本/来源/哈希集中在一处，便于安全审计
  （如对照 CVE 列表）。

具体格式、自动提取规则、构建图归属校验、二进制产物旁侧 legal-info 等
详细设计见 [licensing-sbom.md](licensing-sbom.md)。

## SourceManager 层：消费 index 或 bundle

### 构造

```go
// bundle 模式：版本定死，读 bundle 目录（内含 metadata + tarball）
sourceManager := source.NewSourceManager(targetDir, prebuilts, source.WithBundle(bundleDir))

// index 模式：自动选最新，读 index.json
sourceManager := source.NewSourceManager(targetDir, prebuilts, source.WithIndex(indexPath))
```

- `bundle`/`index` 二选一；bundle 指向**解压后的目录**（框架不管
  下载/打包/解包）；
- `SourceManager` 不 import `registries`，对 index/bundle **只读**；
- 构建过程中唯一写入的是 `dl/` 缓存。

### Fetch 与版本选择

```go
Fetch(name)              // 便捷形式：取该名的最新可解析版本
FetchVersion(name, ver)  // 显式指定版本
```

统一行为：

1. **解析版本**：
   - bundle 模式：查 metadata，`Fetch(name)` 取该名唯一版本（metadata
     定死集合，没有则**报错**，不存在"自动解析最新"兜底）；
     `FetchVersion(name, ver)` 必须命中，否则报错；
   - index 模式：`Fetch(name)` 取 index 中该名的**最新版本**；
     `FetchVersion(name, ver)` 取指定版本，不存在则报错；
2. **返回实例并记录**：返回 `*source.SourcePkg` 并把 `(name, version)`
   实例记入内部待下载列表——返回的实例**不要求此刻磁盘上已有
   tarball**，只要 `Evaluate` 前就位即可。该实例由构建图持有，下载
   步骤会在同一实例上补齐 Version/Path/Hash；
3. **实例去重**：相同 `(name, version)` 的重复 `Fetch` 返回**同一个
   实例**（现状中 gcc 被 Fetch 三次、glibc/python/binutils 各两次都是
   同一 tarball，去重后只下载一次）。

现有 `Fetch` 里从文件名反推版本的逻辑删除；各 `pkgs/build/*` 的
`sourceManager.Fetch(name)` 调用方式不变。

### 下载接口

`Fetch` 之外提供独立的下载接口（如 `Download(ctx)`），在 `Evaluate` 前
由 main 调用，逐实例落实文件：

- `dl/<filename>` 存在 → 计算哈希与基准比对（bundle 模式用 metadata
  实测哈希；index 模式用 index 校验和，缺失则只实测记录），不匹配即
  报错，匹配则直接使用；
- 缓存缺失 → 从 `url` 下载到 `dl/.<filename>.<pid>.part`，边下边校验，
  完成后原子 rename；**全程不写任何配置/锁文件**；
- bundle 目录形态：tarball 已在 bundle 目录内，直接复制到 `dl/`，
  同样校验哈希，无需网络；
- 下载可并发执行；`hashCache` 的并发安全需处理（见待定问题）。

### 入口流程（`./cmd/`）

bundle 生成依赖构建图，因此**触发在 cmd 入口**，代码插在 root
build.Pkg 构造与 `Evaluate` 之间，按 flag 判断：

```go
sm := source.NewSourceManager(targetDir, prebuilts, /* bundle 或 index */)
root, _ := bootstrap.FromSource(prebuilts, sm, opts) // 图构造，Fetch 记录实例

if *genBundle {                       // 例：-gen-bundle <dir>
    if err := sm.GenerateBundle(ctx, *genBundle); err != nil { ... }
    // 生成 bundle 目录（metadata + tarball），之后可继续正常构建
}
if err := sm.Download(ctx); err != nil { ... }       // 落实所有 tarball 到 dl/
// 之后才 Evaluate root
```

- 不传 flag 时就是普通构建：只 `Download` 后 `Evaluate`；
- 公共逻辑（版本解析、下载、写 metadata）提取为共享包，入口只负责
  编排；`cmd/sources-bundle` 之类的独立工具不再需要（或仅作为薄
  包装）。
- `-gen-bundle`、`-bundle`、`-index` 等源码管理 flag 由
  `cmd/internal/buildcmd` 统一提供，所有 bundle 命令（bootstrap、rpi、
  clang、linuxkernel 等）自动具备生成与消费 source bundle 的能力。

### 离线模式

- bundle 目录形态天然支持离线：目录内已有全部 tarball，复制到 `dl/`
  即可；
- index 模式 + `-offline` 标志：tarball 必须已存在于 `dl/`，否则报错。

## 多版本与实例

需求来源：**同一软件包的不同版本**可能同时被需要——host 工具与 target
库版本错开（如 host `util-linux` 2.42 / target 2.38），或 target 内部
需要多个版本。

### 模型

核心原则：**tarball 按 `(name, version)` 全局去重；版本选择是图构造时
的显式声明；同一实例按 `(name, version)` 去重。**

- **构建图本身就是实例图**：`build.Pkg` 是结构体，每个图节点是独立
  实例；`FillDeps` 按字段类型 + 名称解析依赖。同一包构建两次 = 图里
  两个独立节点，类型系统天然支持，无需新机制；
- **需求侧**：需要不同版本的节点用 `FetchVersion(name, ver)` 显式
  声明；**版本本身就是实例身份的一部分**，不需要 variant 之类的额外
  命名；
- **供给侧（index）**：`包名 → 版本列表` 天然支持同名多版本，两个版本
  各自有独立的 url/hash；
- **锁定侧（bundle metadata）**：同一软件包的不同版本是数组里的多条
  记录，实例身份 = `(name, version)`；
- **`Fetch(name)` 的约束**：不指定版本时，语义为"取 index/bundle 中该
  名的最新可解析版本，且**整个构建中该名字只解析一次**"——两处
  `Fetch("bash")` 必然拿到同一版本，杜绝不确定性。

### 示例

```go
// host 节点
hostUL, _ := sm.FetchVersion("util-linux", "2.42.4")
// target 节点
targetUL, _ := sm.FetchVersion("util-linux", "2.38")
```

bundle metadata 中对应两条记录（`name` 相同、`version` 不同），
`dl/` 中是两个不同的 tarball，图里是两个独立的 `SourcePkg` 实例。

## 更新检查

"上游有新版本"的检查由独立 cmd 工具完成（如 `cmd/check-updates`）：

- 加载当前 bundle 的 metadata（或当前钉住的 index）+ 最新 index；
- 对比每个包的版本，输出差异报告（哪些包有新版、新版 URL/哈希）；
- **只报告，不改动**：是否升级由用户决定，升级 = 用 bundle 工具重新
  生成 bundle（或换用新 index）；
- 可由 GitHub Actions 定时跑，报告以 Issue/PR 形式提出。

## 待定问题

1. **index 合并时的同名冲突**：两个 registry 登记了同一 Fetch 名时，
   合并报错还是按确定性规则（如 registry 优先级）取舍？
2. **下载失败语义与并发安全**：部分包下载失败时整体失败还是产出部分
   结果（倾向整体失败，报告缺失清单）；`.part` 文件加 pid 后缀防并发
   覆盖；`hashCache` 无锁 map 在并发下载下的竞态需处理。
3. **`hashCache` 的 mtime 失效边界**：文件被替换但 mtime 不变
   （`cp -p` 等）时会返回陈旧哈希；校验路径建议绕过缓存直接实测，或
   缓存键加入 size。
4. **`Version` 规范字段是否够用**：目前只有 URL/Hash/Sig；如果某些上游
   需要额外信息（如 assets 的多个文件、解压后的目录名），是否加
   `Extra map[string]string` 或让实现扩展？多资产上游（如
   `llvm-project`）"选哪个 asset"的规则应写入各 registry 实现。
5. **index 的本地兜底**：Releases 下载失败时，是否支持仓库内可选目录
   作为离线兜底？
6. **Release tag 策略**：latest / 日期 tag / 两者并行（index 与 bundle
   通用）。
7. **bundle 的再生成策略**：默认"沿用上一版 bundle 版本，只升级指定
   包"，还是"全部取最新"？前者利于可复现，后者利于跟进上游。
8. **sources bundle 的 LICENSE 收集**：已解决，见
   [licensing-sbom.md](licensing-sbom.md)：优先采用源码包内的许可证文件，
   缺失时扫描源码兜底，异常包由配方旁 override 处理。

## 已决定推迟的事项

- **签名验证**：先不做，一步一步来。`Version.Sig` 字段保留（上游
  支持时记录），但验证逻辑与 keyring 管理后续再议；
- **归档自校验**：bundle 分发是手动打包/解压，框架不管，归档完整性
  由分发渠道（如 GitHub Releases）保障，暂不在框架内做；
- **bundle 打包形态**：已裁决为"目录"形态（见上），分发时手动打包、
  下载后手动解压，不再讨论。