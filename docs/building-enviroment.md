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

`build` 依赖（连同它们的运行时依赖）在构建开始前用 `cp -al`（硬链接）合并到
宿主机的 `${TARGET}/tmp/<name>-root/` 目录，再挂载为容器根目录。合并顺序是
每个依赖排在其运行时闭包之后，因此包自身的文件总是优先于其运行时依赖中的
同名文件；同级依赖之间后复制者胜出。合并完成后，executor 会把宿主机的 `/etc/ld.so.cache` 复制进合并
出的根目录，这样容器内合并进来的 host 工具无需再设置 `LD_LIBRARY_PATH` 就能
找到共享库；该缓存只是构建环境的内部提示，不会进入任何软件包的输出。
硬链接使合并几乎不占额外空间、速度很快。该目录在包构建结束后删除；构建失败
时残留，下次构建同一个包时被清理。

容器根目录始终以 overlayfs 挂载（`--overlay-src` + `--overlay`）：合并出的
根目录作为只读 lower 层，upper 和 work 层放在 `${TARGET}/tmp/` 下（与根目录
同一文件系统），写入只落在 upper 层，对同一次包构建的后续命令可见，且不会
修改底层依赖；构建结束后自动清理。

连续命令复用同一组 overlay upper/work 时可能触发 `Device or resource busy`，
原因和重试处理见 [overlay-upperdir-busy.md](overlay-upperdir-busy.md)。

overlayfs 会在传给它的 `workdir` 里创建一个权限为 `0000` 的 `work/` 目录，并在其中
放入 `#<hex>` 命名的临时 whiteout。正常卸载时 `work/` 会被清空（之后普通 `rm` 能删掉
空目录）；若沙箱被强杀或系统在挂载期间重启，这些临时项会残留下来，且因为目录权限为
`0000`，普通删除会失败。executor 的清理在 `os.RemoveAll` 失败后会先把目录权限修回
`0700` 再重试，所以残留会被下一次构建自动清理，不会阻塞构建，也不需要手工处理。

每次 `Run` 在子挂载就位后会把根目录重新挂载为**只读**（`--remount-ro`）：
构建过程不允许往 build 环境的根目录安装任何东西，所有输出只能通过 `/output`
落盘。确实需要写根目录的包（例如必须在容器内运行 `ldconfig` 重建
`/etc/ld.so.cache`）可以调用 `ctx.SetRootWritable()` 取消这次只读重挂载。

之所以不用 overlayfs 挂载 root：依赖很多时 overlayfs 的 mount 选项
（`lowerdir=` 列表）会超过 mount(2) 单页 4096 字节的限制，内核会在被截断的
路径上报 ENOENT。合并成单一目录后彻底避开这个问题。

`runtime` 和 `sysroot` 依赖通过 `--overlay-src` 加 `--ro-overlay /sysroot`
只读地合并到 sysroot（目标依赖树通常很小，不会碰到上述限制）。

`input` 依赖不会自动出现在容器里。包调用 `ctx.Input(path)` 注册一个路径后，
executor 用 `--ro-bind` 把它只读绑定到工作目录 `/build/<目录基名>`；返回值
就是容器内可直接使用的相对路径。基名重复时自动追加 `.1`、`.2` 等后缀。
路径会被校验：绝对路径或越出 target 目录的相对路径返回
`ErrUnsupportedInputPath`。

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

`cmd/internal/buildcmd` 在独立运行时创建自己的 FIFO，并按 `-j` 放入 token。
如果它从另一个 JobServer 环境启动（`MAKEFLAGS` 中包含
`--jobserver-auth=fifo:<path>`，例如作为 GNU make 的 recipe 运行），则改为以
客户端身份连接该 FIFO，直接消费父进程的 token：不再写入自己的 token，退出时也
不会删除父进程的 FIFO；此时 `-j` 不生效。

## 依赖数量与 Bundle

`build` 依赖合并为单一 root 目录后，依赖数量不再有挂载层数的限制。
`sysroot` 仍然逐依赖 overlay 挂载，但目标依赖树通常很小。

Bundle（实现了 `build.PkgProvider` 的普通 `build.Pkg`）仍然有用：它能统一
解析 `dep-name` 标签，减少包定义里需要逐个声明的字段，例如
`pkgs/bundles/bootstrap.Bundle`。参见 [DESIGN.md](../DESIGN.md) 的 “Bundles” 一节。