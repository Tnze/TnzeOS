# Building environment

构建系统基于 bwrap（bubblewrap）运行。沙箱内没有预置的根文件系统：容器里能看到哪些文件，完全由该软件包显式声明的依赖决定。

## 依赖如何挂载

每个依赖通过 `dep-type` 声明自己的角色，executor 据此把它挂载到不同位置：

| 角色      | 挂载位置 | 说明 |
|-----------|----------|------|
| `build`   | `/`      | 编译期使用的 host 工具，例如编译器、`make`、`bash`、`coreutils`。 |
| `runtime` | `/sysroot` | 目标系统运行时依赖。它同时也会出现在编译环境中，因为链接时通常也需要它。 |
| `sysroot` | `/sysroot` | 仅供编译期使用的目标软件包，例如内核头文件；不会进入最终系统。 |
| `input`   | 不自动挂载 | 会先被构建，但包内需要通过 `BuildContext.Input` 显式暴露后才能访问。源码包和打包器使用这种角色。 |

`build` 依赖（连同它们的运行时依赖）通过多个 `--overlay-src` 加一个
`--tmp-overlay /` 合并到根目录，后声明的依赖覆盖先声明的依赖。`runtime` 和
`sysroot` 依赖同理，通过 `--overlay-src` 加 `--ro-overlay /sysroot` 只读地
合并到 sysroot。

`input` 依赖不会自动出现在容器里。包调用 `ctx.Input(path)` 注册一个路径后，
executor 用 `--ro-bind` 把它只读绑定到工作目录 `/build/<目录基名>`；返回值
就是容器内可直接使用的相对路径。基名重复时自动追加 `.1`、`.2` 等后缀。
路径不在 target 目录内时返回 `ErrUnsupportedInputPath`。

## 构建目录

- `BuildContext.Output()` 返回 `/output`，对应宿主机的
  `${TARGET}/tmp/<name>-<version>-<hash>/`，构建成功后重命名到最终位置。
  软件包应当把结果安装到这里，例如 `make install DESTDIR=$(ctx.Output())`。
- 当前工作目录是 `/build`，对应宿主机的 `${TARGET}/build/<name>-<version>-<hash>/`。
  `ctx.Input` 暴露的文件也位于这里。
- 每条命令的输出记录在 `${TARGET}/log/<name>-<version>-<hash>/` 下。
- 构建过程中注册的符号链接通过 bwrap 的 `--symlink` 创建。

每个软件包的输出最终落到 `${TARGET}/<category>/<name>-<version>-<hash>`。
`<category>` 是 `out`（默认）、`src`（源码包）或 `prebuilts`（prebuilt 包）。

## 隔离与网络

bwrap 以 `--unshare-all`、`--clearenv`、`--cap-drop ALL` 启动，只挂载
`/proc`、`/dev` 和一个临时的 `/tmp`。因此：

- 构建过程没有网络访问。
- 环境变量从零开始，软件包需要自己设置 `PATH` 等变量。
- 除了显式声明的依赖、`/output`、`/build` 和 JobServer 之外，容器看不到宿主文件。

## JobServer

并行构建通过一个 JobServer FIFO 协调。`ctx.JobServer()` 返回容器内的 FIFO
路径；使用 GNU make 的软件包通常这样设置：

```go
ctx.SetEnv("MAKEFLAGS", "--jobserver-auth=fifo:"+ctx.JobServer())
```

## 依赖数量与 Bundle

executor 为每个依赖生成一个 `--overlay-src`。依赖数量很多的软件包可能超过
内核允许的 overlay 层数上限。

目前可以用两种方式缓解：

- 用一个 bundle 类型（实现了 `build.PkgProvider` 的普通 `build.Pkg`）统一
  解析依赖，例如 `bundles/bootstrap.Bundle`，减少需要逐个声明的字段；
- 或把多个包合并进同一个输出目录，让 executor 只看到一层。

参见 [DESIGN.md](../DESIGN.md) 的 “Bundles” 一节。