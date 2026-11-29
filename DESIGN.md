# Design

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

Packages that build from an upstream tarball embed a `*source.SourcePkg` as an
`input` dependency:

```go
type MyPackage struct {
	Source *source.SourcePkg `dep-type:"input"`

	Shell     build.Pkg `dep-type:"build" dep-name:"bash|sh"`
	CoreUtils build.Pkg `dep-type:"build" dep-name:"coreutils"`
	Make      build.Pkg `dep-type:"build" dep-name:"make"`
	LibC      build.Pkg `dep-type:"runtime" dep-name:"glibc|musl"`
}
```

`source.SourcePkg` downloads/extracts the tarball and exposes the tree through
`BuildContext.Input`. The package then runs its own build commands, for example:

```go
func (p *MyPackage) Evaluate(ctx build.BuildContext) error {
	src, err := p.Source.Input(ctx)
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

| Role      | Mounted where              | Meaning |
|-----------|----------------------------|---------|
| `build`   | `/`                        | Host tool used while building. |
| `runtime` | `/sysroot`                 | Target package installed in the final system. It is also visible while building, because a runtime dependency is normally needed for linking too. |
| `sysroot` | `/sysroot`                 | Build-only target package. Not installed in the final system. |
| `input`   | not mounted automatically  | Built first, then exposed explicitly with `BuildContext.Input`. Source tarballs and packages packed into an archive use this role. |

A field may have several roles, e.g. `dep-type:"sysroot,runtime"`. The
`dep-name` tag lets `build.Fill` resolve a field by package name; several
alternatives can be listed with `|`.

```go
type MyPackage struct {
	Source    *source.SourcePkg `dep-type:"input"`

	CC        build.Pkg `dep-type:"build" dep-name:"gcc|cc"`
	Make      build.Pkg `dep-type:"build" dep-name:"make"`
	CoreUtils build.Pkg `dep-type:"build" dep-name:"coreutils"`

	LibC         build.Pkg `dep-type:"runtime" dep-name:"glibc|musl"`
	LinuxHeaders build.Pkg `dep-type:"sysroot" dep-name:"linux-headers"`
}
```

`build.Descriptor` reflects over these tags and produces a `PkgDesc`.
`build.Fill` resolves the `dep-name` tags against one or more providers. A
provider is a struct whose fields hold packages; `bundles/common` uses this to
fill its package list from a prebuilt host toolchain.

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
	Descriptor() *PkgDesc
	Evaluate(ctx BuildContext) error
}
```

`Evaluate` runs inside the build sandbox. It reads dependencies through
`BuildContext.Input`, writes its result to `BuildContext.Output`, and runs
commands with `BuildContext.Run`.

## Bundling overlay layers

The bwrap executor mounts one overlay layer per dependency. A package with a
large dependency tree (for example systemd) can exceed the kernel's limit on
the number of overlay layers.

`build/bundle.Bundle` solves this by materializing several packages into one
output directory. The executor still sees a single ordinary package, so it
needs no special handling:

```go
overlay := &bundle.Bundle{
	Name:     "systemd-overlay",
	Version:  "1",
	Packages: []build.Pkg{systemd, glibc, libcap, /* ... */},
}
if err := build.Fill(overlay, providers...); err != nil {
	// CoreUtils is filled from the providers.
	return err
}
```

The bundle copies every member and its runtime closure into one tree, in the
order given, so a later member overrides files from an earlier one just as a
higher overlay layer would. This is deliberately manual: only bundle packages
where the layer count is a real problem, because a bundle hides its members
from consumers and makes rebuilds coarser.

The predefined bundles live in `./bundles` as ordinary library packages; the
executables that run them live in `./cmd`. `bundles/common` defines the
prebuilt host package set and the `base` bundle, which merges the basic build
tools into one layer. Packages depend on it with:

```go
Base build.Pkg `dep-type:"build" dep-name:"base"`
```

`bundles/common` also defines the native `base`/`sysroot` pair. A target
environment is a `bundles/base.Base`, which pairs a host bundle (compiler and
build tools, mounted at `/`) with a sysroot bundle (target libc and headers,
mounted at `/sysroot`). The `Base` implements `build.Provider`, so packages
only declare `base` and `sysroot`; the libc and architecture are chosen by the
version, not by the package. See [docs/bootstrap.md](docs/bootstrap.md).
