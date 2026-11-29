# Bootstrap

Bootstrap 的目标是用一套已经存在的 host 工具，从源码重新构建出同一套工具，并把结果发布成可复用的 prebuilt 集合。

## 目录结构

- `bundles/` 存放可复用的 bundle（库包）：`bundles/common` 定义 prebuilt 集合和 `base` bundle，`bundles/bootstrap` 定义 bootstrap 的源码包集合。
- `cmd/` 存放可执行入口，例如 `cmd/bootstrap`、`cmd/linuxkernel`。入口只负责解析参数、创建 executor，然后构建对应的包。示例和单一目标命令（`helloworld`、`crossgcc`、`linuxkernel`、`riscv-helloworld`）的包定义也放在各自的 `cmd` 目录中。

## 初始环境与 common bundle

初始环境由 `bundles/common` 中的 `HostPrebuiltPkgs` 描述。它列出了所有可用的 prebuilt 软件包及其名称、版本和运行时依赖，例如 `bash`、`coreutils`、`gcc`、`glibc` 等。

这些包对应的目录位于 `${TARGET}/prebuilts/<name>-<version>-<hash>/`。只要目录存在，executor 就会直接使用，不会重新构建。

`bundles/common` 还定义了 `base` bundle：它用 `build/bundle.Bundle` 把基础的 host 工具（bash、coreutils、sed、grep、gawk、m4、diffutils、findutils、tar、gzip、xz、lzip、bison、make、binutils、gcc、perl 以及 glibc 等）合并成一个输出目录。软件包只需声明：

```go
Base build.Pkg `dep-type:"build" dep-name:"base"`
```

即可通过一个 overlay 层获得整套基础构建环境。

## 源码包

`bundles/bootstrap/packages.go` 中的 `Packages` 用 `pkg-name`、`pkg-ver`、`pkg-src` 标签声明每个软件包的源码包；`Packages.Fill` 会：

1. 为每个字段创建 `source.SourcePkg`，并填入对应软件包的 `Source` 字段。
2. 以 prebuilt 集合作为主要 provider，解析每个软件包的 `dep-name` 依赖（包括 `base`）。
3. 对于需要由本次构建提供的依赖（例如新版本的 `readline`、`openssl`），直接把它设置为对应字段。

因此第一次 bootstrap 需要一个可用的 prebuilt 集合；之后就可以用本次构建出的结果替换它。

## 构建与发布

`bundles/bootstrap.New` 负责构建并填充源码包，返回每个包以及它对应的 prebuilt 身份（`Publication`）。它不负责打包。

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

## 依赖数量很多时

基础构建环境已经通过 `common` 的 `base` bundle 合并。对于其他依赖数量仍然超过内核 overlay 层数上限的软件包（例如后续的 systemd），可以按同样方式用 `build/bundle.Bundle` 手工合并。参见 [DESIGN.md](../DESIGN.md) 的 “Bundling overlay layers” 一节。
