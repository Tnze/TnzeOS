# overlay upperdir busy 问题与绕过方案

## 现象

同一个包的连续两条 `Run` 命令偶发失败：

```text
bwrap: Can't make overlay mount on (null) with options upperdir=/proc/self/fd/6,workdir=/proc/self/fd/9,lowerdir=/proc/self/fd/10,userxattr: Device or resource busy
```

内核日志同一时刻会出现：

```text
overlayfs: upperdir is in-use as upperdir/workdir of another mount, mount with '-o index=off' to override exclusive upperdir protection.
```

失败会通过 `context.WithCancelCause` 取消其他并行任务，因此日志里还会伴随大量其他包的 `signal: killed`。

## 原因

executor 在同一个包的所有 `Run` 步骤间复用同一组 overlay 目录：

- root overlay：`${TARGET}/tmp/<name>/overlay-upper` 与 `overlay-work`
- writable input：`${TARGET}/tmp/<name>/input-upper-N` 与 `input-work-N`

overlayfs 通过 upperdir/workdir inode 上的内存标志 `I_OVL_INUSE` 保证独占使用：

- 挂载时在 `ovl_get_upper()` / `ovl_get_workdir()` 中调用 `ovl_inuse_trylock()`；
- 失败时 `ovl_report_in_use()` 在 `index` 开启（Arch 默认 `CONFIG_OVERLAY_FS_INDEX=y`、
  `/sys/module/overlay/parameters/index=Y`）返回 `-EBUSY`；
- 释放在 `ovl_kill_sb()` 中调用 `ovl_inuse_unlock_all()`，时机是前一个 overlay
  superblock 真正销毁时。

关键在于：bwrap 的外层进程会在内层 PID namespace 中的 init 进程完成 `do_exit` /
namespace 清理之前返回命令退出码，因此调用方看到 bwrap 退出时，前一个 bwrap 的
overlay 可能尚未释放。另外，overlay superblock 销毁时 `generic_shutdown_super()`
会 `sync_filesystem(sb)`，经 `ovl_sync_fs()` 同步整个 upper 所在的宿主文件系统
（即 `target` 所在分区）。一个 bwrap 里同时有多个 overlay 时，这些 `cleanup_mnt`
在退出线程的 task_work 中串行执行，前一个 overlay 的整盘 sync 会把后面 overlay
的 `ovl_inuse_unlock_all()` 挡在后面，进一步拉长 EBUSY 窗口。

所以这不是两个 bwrap 并发执行导致，而是“上一次挂载的销毁尚未完成，下一次挂载就开始了”。

## 处理与绕过

当前在 `build/exec/executor.go` 的 `runBwrapAttempt` 中做退避重试
（见 `build/exec/retry.go`）：

- 仅在 bwrap 以退出码 1 失败、且日志中命令行头之后的内容恰好是一行
  `Can't make overlay mount on ... with options ... upperdir=... workdir=...`
  错误时才重试；这证明命令尚未执行，重试没有副作用；
- 有命令输出、stderr 超长或错误格式不符时不重试；
- 每次重试重建日志文件，只保留最后一次尝试的日志；
- 退避从 10ms 开始指数增长，封顶 500ms，最多 20 次 / 总计 10s，并响应
  `context.Context` 取消。

## 备选方案：bwrap `--as-pid-1`

默认情况下 bwrap 会在 PID namespace 里创建一个 PID 1 reaper 进程，命令作为
PID 2 运行；命令退出后外层 bwrap 先返回，reaper 还在 `do_exit` 中处理
namespace 清理。加上 `--as-pid-1` 后不再创建 reaper，命令直接作为 PID 1 运行，
外层 bwrap 会等它彻底退出；PID 1 的 `do_exit` 会在变成 zombie 前完成
`put_mnt_ns → cleanup_mnt → ovl_kill_sb → ovl_inuse_unlock_all()`，因此 bwrap
返回时 overlay 已经释放。实测立即重挂不再出现 EBUSY，退出码和取消
（配合 `--die-with-parent`）也正常。

代价：

- 每条 `Run` 都会同步等待命令的完整退出清理，其中包括
  `ovl_sync_fs() → sync_filesystem(upper_sb)`（同步整个 target 所在宿主文件
  系统），在高并行、脏页多时可能增加命令耗时；
- 命令以 PID 1 运行：默认忽略无 handler 的 SIGTERM/SIGINT 等信号、不再有
  bwrap reaper 回收孤儿进程；PID 1 退出时内核会直接杀掉 PID namespace 内
  剩余进程。构建工具一般不受影响，但与默认模式语义不同。

当前先不启用此方案，保留重试作为默认处理。

不推荐的做法：

- 固定 sleep：整盘 sync 时长受负载和脏页影响，不可靠；
- 等待内层 bwrap 进程彻底退出（subreaper / wrapper）：会把每条命令都卡在
  `sync_filesystem(upper_sb)` 上；
- 把所有命令塞进单个 bwrap：`Run` 之间可能修改环境变量、登记输入，语义不兼容。

## 参考源码（Linux 7.3.11）

- `fs/overlayfs/util.c`：`ovl_inuse_trylock()`、`ovl_inuse_unlock_all()`
- `fs/overlayfs/super.c`：`ovl_report_in_use()`、`ovl_get_upper()`、
  `ovl_get_workdir()`、`ovl_sync_fs()`、`ovl_kill_sb()`
- `fs/namespace.c`：`put_mnt_ns()`、`namespace_unlock()`、
  `mntput_no_expire_slowpath()`、`cleanup_mnt()`
- `fs/super.c`：`deactivate_super()`、`generic_shutdown_super()`
- `kernel/exit.c`、`kernel/nsproxy.c`：进程退出时的 namespace 释放路径
