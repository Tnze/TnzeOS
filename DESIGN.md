# Design

> 注意：构建模型（`Pkg` 接口、依赖声明与哈希计算）的新设计见
> [docs/build-model.md](docs/build-model.md)；本文档中涉及 `PkgDesc`、`dep-type` 标签和
> `Descriptor` 哈希的章节待随实现迁移同步更新。

## How to define a package

To define a package, the management system wants to know:

- Where does its source code come from?
- What are its compile-time requirements?
- What are its runtime requirements?
- How is it built from source?

A package is a Go type that implements the `build.Pkg` interface. Its
dependencies are ordinary struct fields tagged with `dep-type`.

```go
type MyPackage struct {
	// ...Dependencies
	// ...Build options
}
```

## Source tarballs

Packages that build from an upstream tarball embed a `build.Pkg` as an `input`
dependency, usually a `*source.SourcePkg` obtained from a `source.SourceManager`:

```go
type MyPackage struct {
	Source build.Pkg `dep-type:"input"`

	Shell     build.Pkg `dep-type:"build" dep-name:"bash|sh"`
	CoreUtils build.Pkg `dep-type:"build" dep-name:"coreutils"`
	Make      build.Pkg `dep-type:"build" dep-name:"make"`
	LibC      build.Pkg `dep-type:"runtime" dep-name:"glibc|musl"`
}
```

`source.SourceManager.Fetch(name)` finds `${TARGET}/dl/<name>-<version>.tar.*`,
computes its hash and returns a `*source.SourcePkg` (category `src`). The
package then runs its own build commands, for example:

```go
func (p *MyPackage) Evaluate(ctx build.BuildContext) error {
	src, err := ctx.Input(build.OutputPath(p.Source))
	if err != nil {
		return err
	}
	if err := ctx.Run(filepath.Join(src, "configure"), "--prefix=/usr"); err != nil {
		return err
	}
	if err := ctx.Run("make"); err != nil {
		return err
	}
	return ctx.Run("make", "install", "DESTDIR="+ctx.Output())
}
```

## Dependencies

There are different kinds of dependencies. For the most complex case --
cross-compiling a package -- all of them matter at once:

- The source tarball itself.
- A compiler/toolchain and other host tools: `bash`, `python`, `perl`,
  `make`, `coreutils`, `diffutils`, `binutils`, `findutils`, `m4`, `flex`,
  `bison`, ...
- The dependencies of those tools, such as `glibc`.
- Runtime dependencies: shared libraries and executables that run on the
  target machine.
- Build-only target packages, such as kernel headers, that belong in the
  target sysroot but are not installed in the final system.

Each dependency declares one or more roles with a `dep-type` tag:

| Role       | Mounted where               | Meaning |
|------------|-----------------------------|---------|
| `build`    | `/`                         | Host tool used while building. |
| `runtime`  | `/sysroot`                  | Target package installed in the final system. It is also visible while building, because a runtime dependency is normally needed for linking too. |
| `sysroot`  | `/sysroot`                  | Build-only target package. Not installed in the final system. |
| `input`    | not mounted automatically   | Built first, then exposed explicitly with `BuildContext.Input`. Source tarballs and packages packed into an archive use this role. |
| `optional` | (modifier)                  | A missing provider is not an error; the field stays `nil`. |

A field may have several roles, e.g. `dep-type:"sysroot,runtime"`. The
`dep-name` tag lets `build.FillDeps` resolve a field by package name; the tag
value is a regular expression, so several alternatives can be listed with `|`.

```go
type MyPackage struct {
	Source    build.Pkg `dep-type:"input"`

	CC        build.Pkg `dep-type:"build" dep-name:"gcc|cc"`
	Make      build.Pkg `dep-type:"build" dep-name:"make"`
	CoreUtils build.Pkg `dep-type:"build" dep-name:"coreutils"`

	LibC         build.Pkg `dep-type:"runtime" dep-name:"glibc|musl"`
	LinuxHeaders build.Pkg `dep-type:"sysroot" dep-name:"linux-headers"`
}
```

`build.Descriptor` reflects over these tags and produces a `PkgDesc`.
`build.FillDeps(hostPkgs, targetPkgs, pkg)` resolves the `dep-name` tags:
`build` dependencies against the host provider and `runtime`/`sysroot`
dependencies against the target provider. A provider is anything implementing
`build.PkgProvider` (`AllPkgs() iter.Seq[Pkg]`); `build.SimpleProvider` adapts
a package list and `build.MultiProvider` merges providers. A bundle such as
`pkgs/bundles/bootstrap.Bundle` doubles as both host and target provider.

The `PkgDesc` is the identity of a package. Its name, version, category,
configuration and full dependency tree are hashed, so two packages with the
same hash have the same output and the executor can skip rebuilding one.

## Dependency variants

In usual package managers, a package `foo` can be split into multiple variants.
For most uses, only dynamic libraries (`.so`) are installed by the default
`libfoo` package. For development, `libfoo-dev` adds headers and static
libraries (`.a`). Optionally, `libfoo-man` or `libfoo-docs` provides man pages.

The current packages install everything into one output tree. If variants are
needed later, they can be modelled as separate `build.Pkg` values with
different names.

## The `Pkg` interface

A package cannot decide where it is installed; the executor makes that
decision from the dependency roles. A package only describes itself and knows
how to build its own output.

```go
type Pkg interface {
	Name() string
	Version() string
	Category() PkgCategory
	Evaluate(ctx BuildContext) error
}
```

`Evaluate` 只通过 `BuildContext` 录制构建步骤和依赖声明，不直接执行；包的身份由录制内容
和依赖身份共同决定。详见 [docs/build-model.md](docs/build-model.md)。

`Evaluate` runs inside the build sandbox. It reads dependencies through
`BuildContext.Input`, writes its result to `BuildContext.Output`, and runs
commands with `BuildContext.Run`. See
[docs/building-enviroment.md](docs/building-enviroment.md) for the sandbox
layout.

## Bundles

The bwrap executor merges the `build` dependencies into a single root
directory with hard-linked copies (`cp -al`) and mounts it as a read-only
overlay, so the root no longer grows with the dependency count. The `sysroot` is still mounted as
one overlay layer per dependency, which is fine for the typically small
target dependency trees.

A bundle is an ordinary `build.Pkg` whose struct fields hold the other
packages and implement `build.PkgProvider`. The executor sees each member as
an individual package and mounts them as usual, but `build.FillDeps` can
resolve `dep-name` tags against the whole bundle at once, so consumers only
need a few fields instead of listing every tool in the tree.

The bootstrap bundle (`pkgs/bundles/bootstrap.Bundle`) plays both roles:
`FromPrebuilts` fills it from an existing `${TARGET}/prebuilts` directory
(producing `*prebuilt.PrebuiltPkg` placeholders), and `FromSource` fills it
with source packages that rebuild the same set. See
[docs/bootstrap.md](docs/bootstrap.md).