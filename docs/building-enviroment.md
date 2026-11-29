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

`build` 依赖通过多个 `--overlay-src` 加一个 `--tmp-overlay /` 合并到根目录，
后声明的依赖覆盖先声明的依赖。`runtime` 和 `sysroot` 依赖同理，通过
`--overlay-src` 加 `--ro-overlay /sysroot` 只读地合并到 sysroot。

`input` 依赖不会自动出现在容器里。软件包调用 `ctx.Input(path)` 后，该路径会
以只读方式绑定到 `/build/<name>`，返回值就是容器内可直接使用的相对路径。

## 构建目录

- `BuildContext.Output()` 返回 `/output`。软件包应当把结果安装到这里，
  例如 `make install DESTDIR=$(ctx.Output())`。
- 当前工作目录是 `/build`，`ctx.Input` 暴露的文件也位于这里。
- 构建过程中注册的符号链接通过 bwrap 的 `--symlink` 创建。

每个软件包的输出最终落到 `${TARGET}/<category>/<name>-<version>-<hash>`。
`<category>` 是 `out`、`src` 或 `prebuilts`。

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

executor 为每个依赖生成一个 `--overlay-src`。systemd 这类依赖很多的软件包
可能超过内核允许的 overlay 层数上限。

`build/bundle.Bundle` 可以把一组软件包及其运行时闭包合并成一个输出目录，
executor 只会看到这一个普通包。哪些包需要合并由 Go 代码手工决定，不会自动
进行；参见 [DESIGN.md](../DESIGN.md) 的 “Bundling overlay layers” 一节。

基础的 host 工具已经由 `bundles/common` 的 `base` bundle 合并。软件包通过
`Base build.Pkg \`dep-type:"build" dep-name:"base"\`` 声明它，同时用
`Sysroot build.Pkg \`dep-type:"sysroot" dep-name:"sysroot"\`` 声明目标
sysroot。预定义的 bundle 位于 `./bundles`，可执行入口位于 `./cmd`。

`bundles/base` 把这两个 bundle 组合成一个目标环境 `Base`：host bundle 挂载到
`/`，提供构建工具和目标编译器；sysroot bundle 挂载到 `/sysroot`，提供目标
libc 和内核头文件。`Base` 实现了 `build.Provider`，所以 `build.Fill(pkg, base)`
会同时解析 `base` 和 `sysroot`，并填入包的 `Target` 字段。
