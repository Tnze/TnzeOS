# Configurate `--with-sysroot` option

许多包的构建流程中，在 `make` 前都需要执行一个 `./configure` 脚本，用于指定一些构建参数。
其中除了常见的 `--prefix`，还有一个 `--with-sysroot` 参数的用法值得留意。

## 背景

此事需要从交叉编译机制讲起，为了避免交叉编译中误引用宿主机的头文件和库，在交叉编译时可以通过 `gcc --sysroot=<path>` 
告知编译器从哪个路径查找头文件和库。

对一个 native 编译器来说，其默认查找路径就是当前系统的根目录 `/`，
而对一个 cross 编译器来说，其查找路径绝不应该是 `/`，因此 gcc 允许在构建交叉编译工具链时，指定一个默认的 sysroot 路径。

## GCC 的 `--with-sysroot`

当构建一个交叉 GCC 本身时，必须在 configure 阶段通过 `--with-sysroot` 参数显式指定一个默认 sysroot 路径。
需要注意的是，**此时通过 `--with-sysroot` 指定的路径，是编译出来的 gcc 在交叉构建其他软件时，使用的默认 `--sysroot` 路径**。

## GNU Autoconf 的 `--with-sysroot`

GNU Autoconf 是 GNU 构建系统的核心组件之一，用于生成前面提到的 `./configure` 脚本。

基于这套工具生成的 configure 脚本，基本都支持 `--with-sysroot`，但是坑人的是，此处该选项的意义与 GCC 不同。
**通过 `--with-sysroot` 指定的路径，是编译该软件时传递给 gcc 的 `--sysroot` 的路径。**

## GCC 的 `--with-build-sysroot`

构建 GCC 本身时，希望指定 `--sysroot` 怎么办呢？用 `--with-build-sysroot` 参数吗？

其实不然，`--with-build-sysroot` 参数的作用如下：
对加拿大交叉编译（即 `--build`, `--host`, `--target` 三个架构均不相同）情形，需要指定 `--target` 所需的 sysroot，
以便 GCC 从中查找 libc、kernel-headers 等头文件，用于编译 libc++.so 等在 target 上运行的库。

因此虽然 `--with-build-sysroot` 中带着 “build”，其实它是 `--target` 的 sysroot。

那么 `--host` 的 sysroot 怎么指定呢？
不好意思，要这样做：

```
--with-gmp=/sysroot/usr  \
--with-mpfr=/sysroot/usr \
--with-mpc=/sysroot/usr
```

是的，要手工指定这三个库的路径。

## 结束

希望这篇文章能给解决大家可能会遇到的疑问。

Regards,
Tnze
