# Design

# How to define a package

To define a package, the management system wants to know:

- Where to download its source code?
- What are its all compile time requirements?
- What are its compile time requirements?
- How to compile it from source?

To do so, we define a structure for each package like this.

```go
type MyPackage struct {
	// ...Source
	// ...Dependencies
	// ...Build Commands
}
```

## Source URLs

TODO

## Dependencies

There can be different types of dependencies for a package.
Considering the most complex case -- when you cross-compiling a package.

- It's source code is one of itself's dependency. Used on build time.
- A compiler/toolchain is required for sure.
- Other dependencies for the building host environment.
  For example, the `bash`, `python` or `perl` for executing building scrips,
  building system like `make`, `meson` or `bazel`,
  utilities like `coreutils`, `diffutils`, `binutils` and `findutils`,
  other required pre-processors like `m4`, `flex` and `bison`.
- The dependencies of dependencies. For example, the `glibc`.
- The runtime dependencies. This is likely to be a dynamic library or executables runs on target machine.

To describe all of these dependency types, we focoused on each one's characteristics:

- Where should it go to? Dependency libraries goes to sysroot. Host tools go to build-root.
- Does this dependency splites to multiple parts? For example, `.so`s and executables are runtime dependencies, `.a`s and `.h`s are compile time dependencies, maybe there are manpages.

We use tags to marking dependency behaviors above.

```go
type MyPackage struct {
	Source    Pkg `dep-type:"source"`
	CC        Pkg `dep-type:"build"`
	Make      Pkg `dep-type:"build" dep-name:"make"`
	CoreUtils Pkg `dep-type:"build" dep-name:"coreutils"`

	LibC Pkg `dep-type:"runtime" dep-name:"glibc|musl"`
}
```

The structure implement `Pkg` interface.
So one package can be declared as other's dependency.

By default, the "build" dependencies are provided in the root
of the building environment (`/`). The "runtime" dependencies
are provided in the "sysroot" dir. You could get this path
from the executing context object.

### Dependency variants

In usual package managers, a package `foo` can be 
split into multiple variants.
For most uses, only dynamic libraries (`.so`) are installed by default `libfoo` package.
For developments, you can install `libfoo-dev` for header files and static libraries (`.a`).
Optionally, a `libfoo-man` or `libfoo-docs` provides manpages.

## The `Pkg` interface

The package cannot decide where it to be installed to,
the building framework make the decision.

```go
type Pkg interface {
	Evaluate(ctx Context)
}
```
