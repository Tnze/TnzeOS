# Bootstrap

Bootstrap 的目标是用一套已经存在的 host 工具，从源码重新构建出同一套工具，并把结果发布成可复用的 prebuilt 集合。

## 初始环境

初始环境由 `bundles/bootstrap/prebuilt.go` 中的 `HostPrebuiltPkgs` 描述。它列出了 bootstrap 依赖的 prebuilt 软件包及其名称、版本和运行时依赖，例如 `bash`、`coreutils`、`gcc`、`glibc` 等。

这些包对应的目录位于 `${TARGET}/prebuilts/<name>-<version>-<hash>/`。只要目录存在，executor 就会直接使用，不会重新构建。

## 源码包

`bundles/bootstrap/packages.go` 中的 `Packages` 用 `pkg-name`、`pkg-ver`、`pkg-src` 标签声明每个软件包的源码包；`Packages.Fill` 会：

1. 为每个字段创建 `source.SourcePkg`，并填入对应软件包的 `Source` 字段。
2. 以 prebuilt 集合作为主要 provider，解析每个软件包的 `dep-name` 依赖。
3. 对于 prebuilt 中还没有的库（例如刚加入的 `readline`、`openssl`），直接使用本次构建中的包作为依赖。

因此第一次 bootstrap 需要一个可用的 prebuilt 集合；之后就可以用本次构建出的结果替换它。

## 构建与发布

`bundles/bootstrap/main.go` 会：

1. 构建 `Packages` 中所有需要的源码包。
2. 用 `publications` 把每个源码包与它的 prebuilt 身份配对。
3. 交给 `PackPkg` 打包。

`PackPkg` 是一个普通的 `build.Pkg`。所有待打包的软件包都是它的 `input` 依赖：executor 会先构建它们，但不会自动挂载；`PackPkg.Evaluate` 通过 `build.BuildContext.Input` 逐个暴露，再用 `tar` 打包。归档中的每个目录都会被重命名为对应的 prebuilt 全名，因此解压到 `${TARGET}/prebuilts` 后可以直接作为下一轮 bootstrap 的初始环境。

运行：

```sh
go run ./bundles/bootstrap
```

归档位于 `${TARGET}/out/<pack-full-name>/bootstrap.tar.gz`。

## 依赖数量很多时

Bootstrap 中的每个包仍然按依赖逐层挂载。如果某个软件包的依赖数量超过内核允许的 overlay 层数（例如后续的 systemd），可以用 `build/bundle.Bundle` 把若干依赖手工合并成一个输出目录。参见 [DESIGN.md](../DESIGN.md) 的 “Bundling overlay layers” 一节。
