# Bootstrap

`bootstrap` 使用已有的 prebuilt host 工具从源码重建同一套工具，并打包成新的
prebuilt 归档。它是当前唯一可用的完整构建流程；产出的归档解压到
`${TARGET}/prebuilts` 后可以重新构建自己。

bootstrap bundle 只包含重建自举工具链所必需的关键路径包（工具链、基础命令和
源码解压工具）。不在关键路径上的软件包（例如 Python、OpenSSL 以及 Python 的
可选扩展库）不在 bundle 中，可以在此之上单独从源码构建。

## 目录结构

- `pkgs/bundles/bootstrap`：bootstrap 的包定义。
  - `bundle.go` 定义 `Bundle` 结构体（所有软件包字段）和 `FromPrebuilts`、
    `FromSource` 两个构造函数；
  - `tarball.go` 定义 `TarballPkg`，把整个 bundle 打包成归档；
  - `specialpkg.go` 提供 `NewCCPkg`、`NewPythonPkg` 等包装，让包实现
    `build.CCPkg`、`build.PythonPkg` 接口。
- `pkgs/prebuilt`：`PrebuiltPkg` 表示一个已存在的 prebuilt 包，只是占位；
  它的 `Evaluate` 总是返回 `ErrNotBuilt`。
- `pkgs/source`：`SourcePkg` 表示 `${TARGET}/dl` 下的源码 tarball，`Evaluate`
  把它解压到输出目录。
- `cmd/bootstrap`：可执行入口。只负责解析参数、创建 executor，然后构建
  tarball 包。

## 初始环境：prebuilts 集合

`${TARGET}/prebuilts/` 下的每个目录对应一个 prebuilt 软件包，目录名格式为
`<name>-<version>-<sha3-256>`（64 个十六进制字符）。`pkgs/bundles/bootstrap` 的
`FromPrebuilts` 扫描该目录，用正则匹配目录名，为 `Bundle` 的每个字段填入
`*prebuilt.PrebuiltPkg`；找不到必需包时报错，并手工修正包之间的运行时依赖
（例如 `glibc` 依赖内核头文件、`gcc` 依赖 gmp/mpfr/mpc/binutils 等）。

只要对应输出目录已经存在，executor 就直接复用，不会重新构建。

## 源码包

`pkgs/bundles/bootstrap.FromSource(prebuilts, sourceManager, options)` 用
`source.SourceManager` 从 `${TARGET}/dl` 获取每个包的源码 tarball，然后按
依赖顺序创建源码包：

1. host python（运行在 build 机器上，glibc 构建脚本需要）：用预编译的
   bootstrap 工具链从 Python 源码构建，是中间工具，不属于 bundle 输出。
2. 内核头文件（`linux-headers`，架构由 `options.Arch` 决定）。
3. Canadian cross 工具链：交叉 binutils → gcc-initial（只支持 C）→
   glibc-initial → 交叉 gcc（`pkgs/build/gnu/gcc/cross.go` 的 `CrossFromSource`）。
4. 用交叉工具链构建目标工具链和库：glibc、binutils、gcc（同时派生出 target
   `libgcc` / `libstdcxx` 运行时包）、coreutils、util-linux、bash、gawk、
   gmp/mpfr/mpc、grep、sed、bison、tar、gzip、xz、bzip2、make、m4。

每个 `pkgs/build/*` 包的 `FromSource` 函数自己调用 `sourceManager.Fetch(name)`、
设置字段并调用 `build.FillDeps` 解析依赖。第一次 bootstrap 需要一个可用的
prebuilt 集合；之后就可以用本次构建出的结果替换它。

## 构建与发布

`cmd/bootstrap` 的流程：

1. `bootstrap.FromPrebuilts` 读取 `${TARGET}/prebuilts`。
2. `bootstrap.FromSource` 创建源码包 bundle。
3. `bundle.Tarball(".tar.gz")` 返回 `TarballPkg`：所有待打包的包都是它的
   `input` 依赖；executor 会先构建它们，但不会自动挂载，
   `TarballPkg.Evaluate` 通过 `BuildContext.Input` 逐个暴露，再用 `tar`
   打包。
4. `build.FillDeps(prebuilts, nil, tarball)` 填入 `tar`、`gzip` 等打包工具。
5. 用 bwrap executor 构建 tarball 包。

归档位于 `${TARGET}/out/bootstrap-1.0.0-<hash>/bootstrap.tar.gz`。归档中的
每个目录就是包的完整输出目录（`<name>-<version>-<hash>`），解压到
`${TARGET}/prebuilts` 后可以直接作为下一轮 bootstrap 的初始环境。

运行：

```sh
# 本机架构（native）
go run ./cmd/bootstrap

# 显式指定目标架构
go run ./cmd/bootstrap -arch aarch64
go run ./cmd/bootstrap -arch arm64

# 在 x86_64 上交叉生成 aarch64 的 prebuilt 集（Canadian cross）
# 新目录需要先放入 build 机器的 prebuilt 集
mkdir -p target-aarch64 && cp -a target/prebuilts target-aarch64/
go run ./cmd/bootstrap -arch aarch64 -target target-aarch64
```

可用参数：

| 参数 | 默认值 | 说明 |
|------|--------|------|
| `-target` | `target` | 输出目录，prebuilts、源码、中间结果都在这里。 |
| `-arch` | 宿主架构 | 目标架构。接受 Go 名称（`amd64`、`arm64`、`riscv64`）以及别名（`x86`、`x86_64`、`aarch64`、`riscv`）。 |
| `-j` | CPU 数 | 并行构建任务数。 |
| `-debug` | `false` | 输出调试日志。 |
| `-fixprebuilts` | `false` | 当包的哈希与 prebuilt 目录不一致时，把旧目录重命名成新的 `<name>-<version>-<hash>` 路径后继续。 |

build 机器就是运行 `${TARGET}/prebuilts` 里 prebuilt 工具的机器。build 机器的
triplet 由 `runtime.GOARCH` 推断（`gnu.TargetTriplet`），目标 triplet 由
`-arch` 推断：

- prebuilt 架构和 `-arch` 相同 → native 构建，直接用这套 prebuilt 重建自己；
- prebuilt 架构和 `-arch` 不同 → 自动走 **Canadian cross**：先用 prebuilt 工具
  构建一套以 `-arch` 为 target 的交叉工具链（`crossToolsTriplets`：
  `--build=<host> --host=<host> --target=<arch>`），再用它重建整个 prebuilt 集。

所以在 x86_64 上使用 x86_64 prebuilt 集，只写 `-arch aarch64` 就会生成
aarch64 的 prebuilt 归档，反过来也一样。不同架构（或不同 build 机器）应使用
不同的 `-target` 目录，避免中间输出和 prebuilt 目录互相覆盖。

## 交叉构建的处理

- 交叉工具链本身额外启用 `c,c++` 语言，构建时关闭 bootstrap、shared、threads
  等特性，并用 `--with-sysroot=/sysroot`。
- glibc、binutils 等目标包使用 `gnu.PlatformTriplets`
  （`Build=host, Host=target, Target=target`）调用 autoconf。
- 需要运行在 build 机器上的辅助程序时，用 `NewCCPkg` 包装 prebuilt gcc，或
  用 `NewPythonPkg` 包装 host python，让包的 `HostCC`/`HostPython` 字段拿到
  正确的编译器/解释器名字。
- python 通过 `config.site` 回答无法在容器内运行的探测（`getaddrinfo`、
  `/dev/ptmx` 等），并用 `--with-build-python` 指向 build 机器的解释器。
- diffutils 同样用内嵌 `config.site` 预置 gnulib 缓存变量（
  `gl_cv_func_strcasecmp_works` 等），跳过交叉编译时无法运行的测试程序。
- ncurses cross 构建使用 `--disable-stripping`，因为容器内不能运行目标
  `strip`。

## 依赖数量很多时

对于依赖数量超过内核 overlay 层数上限的软件包（例如后续的 Python、systemd），
可以把一组包合并进一个 bundle 类型，让 executor 只看到更少的挂载层；也可以
参照 `pkgs/bundles/bootstrap.Bundle` 的做法，用一个 provider 统一解析依赖。
参见 [DESIGN.md](../DESIGN.md) 的 “Bundles” 一节。