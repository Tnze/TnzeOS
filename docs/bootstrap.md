# Bootstrap

整套构建分三层：

1. `bootstrap`：host 工具链（glibc + x86_64），自举：它产出的 tarball 解压到 `prebuilts/` 后可以重新构建自己。
2. `base`：目标构建环境，在 bootstrap 产出的 prebuilt 之上构建，按 libc（glibc/musl）和架构（amd64/aarch64/riscv/...）产生不同变体。
3. 其他软件包：在 `base` 之前构建，从 `base` 获得编译器和目标 libc，不关心具体是 glibc 还是 musl。

## 目录结构

- `bundles/` 存放可复用的 bundle（库包）：
  - `bundles/common` 定义 bootstrap 的 prebuilt 集合，以及 native 构建用的 `base`/`sysroot` bundle；
  - `bundles/bootstrap` 定义 bootstrap 的源码包集合；
  - `bundles/base` 定义目标环境的 `Base` 变体（host bundle + sysroot bundle）。
- `cmd/` 存放可执行入口，例如 `cmd/bootstrap`、`cmd/linuxkernel`。入口只负责解析参数、创建 executor，然后构建对应的包。示例和单一目标命令（`helloworld`、`crossgcc`、`linuxkernel`、`riscv-helloworld`）的包定义也放在各自的 `cmd` 目录中。

## 初始环境与 common bundle

初始环境由 `bundles/common` 中的 `HostPrebuiltPkgs` 描述。它列出了所有可用的 prebuilt 软件包及其名称、版本和运行时依赖，例如 `bash`、`coreutils`、`gcc`、`glibc` 等。

这些包对应的目录位于 `${TARGET}/prebuilts/<name>-<version>-<hash>/`。只要目录存在，executor 就会直接使用，不会重新构建。

`bundles/common` 还定义了 native 构建使用的两个 bundle：

- `base`：把基础 host 工具（bash、coreutils、sed、grep、gawk、m4、diffutils、findutils、tar、gzip、xz、lzip、bison、make、binutils、gcc、perl 以及 glibc 等）合并成一个输出目录，挂载到 `/`。
- `sysroot`：把 glibc 和内核头文件合并成一个输出目录，挂载到 `/sysroot`。

软件包声明：

```go
Base    build.Pkg `dep-type:"build" dep-name:"base"`
Sysroot build.Pkg `dep-type:"sysroot" dep-name:"sysroot"`
```

即可通过两个 overlay 层获得完整的构建环境。目标架构的 `base` 变体会用交叉工具链和对应目标的 sysroot 替换这两个 bundle。

## 源码包

`bundles/bootstrap/packages.go` 中的 `Packages` 用 `pkg-name`、`pkg-ver`、`pkg-src` 标签声明每个软件包的源码包；`Packages.Fill` 会：

1. 为每个字段创建 `source.SourcePkg`，并填入对应软件包的 `Source` 字段。
2. 以 prebuilt 集合作为主要 provider，解析每个软件包的 `dep-name` 依赖（包括 `base`）。
3. 对于需要由本次构建提供的依赖（例如新版本的 `readline`、`openssl`），直接把它设置为对应字段。

因此第一次 bootstrap 需要一个可用的 prebuilt 集合；之后就可以用本次构建出的结果替换它。

## 构建与发布

`bundles/bootstrap.New` 负责准备并填充源码包，返回每个包以及它对应的 prebuilt 身份（`Publication`）。它不负责构建，也不负责打包。

`cmd/bootstrap` 是可执行入口，负责：

1. 调用 `bootstrap.New`。
2. 把返回的 `Publication` 转换成 `Item`。
3. 用 `cmd/bootstrap/pack.go` 中定义的 `PackPkg` 打包。

`PackPkg` 属于 bootstrap 命令而不是 `bundles/bootstrap`，因为它描述的是这个命令如何发布结果，而不是一个可复用的软件包集合。它是一个普通的 `build.Pkg`。所有待打包的软件包都是它的 `input` 依赖：executor 会先构建它们，但不会自动挂载；`PackPkg.Evaluate` 通过 `build.BuildContext.Input` 逐个暴露，再用 `tar` 打包。归档中的每个目录都会被重命名为对应的 prebuilt 全名，因此解压到 `${TARGET}/prebuilts` 后可以直接作为下一轮 bootstrap 的初始环境。

运行：

```sh
go run ./cmd/bootstrap
```

归档位于 `${TARGET}/out/<pack-full-name>/bootstrap.tar.gz`。

## base 变体

`base` 不是单个 bundle，而是一对 bundle。executor 有两个挂载点，刚好对应它们：

| 部分 | dep-type | 挂载点 | 内容 |
|------|----------|--------|------|
| host bundle | `build` | `/` | bootstrap 的常用构建工具 + 目标 binutils + 目标 gcc |
| sysroot bundle | `sysroot` | `/sysroot` | 目标 libc + 内核头文件 |

拆成两个 bundle 是必须的：目标 libc 的头文件必须出现在 `/sysroot`，不能混进 host 的 `/usr/include`，否则会污染 host 编译器自己的头文件搜索路径。

`bundles/base` 的 `Base` 把两者放在一起，并实现 `build.Provider`，所以 `build.Fill(pkg, base)` 会把 `dep-name:"base"` 解析为 host bundle、`dep-name:"sysroot"` 解析为 sysroot bundle。`Base.Fill` 还会把包里的 `Target` 字段填成变体的 triplet。

软件包的统一定义：

```go
type Foo struct {
	Source  *source.SourcePkg `dep-type:"input"`
	Base    build.Pkg `dep-type:"build" dep-name:"base"`
	Sysroot build.Pkg `dep-type:"sysroot" dep-name:"sysroot"`
	Target  string
}
```

`Target` 为空表示 native 构建（bootstrap 自己）；否则 `autoconf.TargetArgs` 会加上 `--host=$Target CC=$Target-gcc`。编译器和 libc 都来自 base，包不需要声明 `CC` 或 `LibC` 依赖。保留显式的 `Target` 既描述架构，也方便以后换成 clang（clang 需要 `--target` 参数）。

`base` 只包含真正通用的工具。像 python、openssl、ncurses 这样的可选依赖不在 base 里，由具体包声明，或者由 `cmd` 定义的更大 bundle 提供，避免依赖泄漏到所有软件包。

构建一个 base 变体：

```sh
go run ./cmd/base -libc musl -triplet x86_64-linux-musl -arch x86
```

`cmd/base` 会先构建 host bundle（工具链 + 通用工具），再构建 sysroot bundle。工具链是缓存到 `${TARGET}/out` 的普通包，后续构建会直接复用。

### musl 变体

`base.New(prebuilts, base.Options{Kind: base.Musl, Target: "x86_64-linux-musl", ...})` 使用和 cross toolchain 相同的分阶段机制构建：

```
binutils -> linux headers -> gcc-initial -> musl -> gcc
```

得到的 gcc 是真正的 musl 交叉编译器，host bundle 提供 `<target>-gcc`，sysroot bundle 提供 musl 和内核头文件。这和 `cmd/crossgcc` 是同一套机制，不需要 `musl-gcc` specs wrapper。

## 依赖数量很多时

基础构建环境已经通过 `common` 的 `base` bundle 合并。对于其他依赖数量仍然超过内核 overlay 层数上限的软件包（例如后续的 systemd），可以按同样方式用 `build/bundle.Bundle` 手工合并。参见 [DESIGN.md](../DESIGN.md) 的 “Bundling overlay layers” 一节。
