// Package autoconf contains helpers for packages that use the ubiquitous
// `./configure && make && make install` build flow.
package autoconf

import (
	"hash"
	"path/filepath"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/pkgs/source"
)

// Config hashes the configure and make flags into h. Flags affect the output,
// so packages whose flags come from package-level constants must write them
// into [build.PkgDesc.ExtraConfig].
func Config(h hash.Hash, configureArgs, makeArgs []string) {
	for _, arg := range configureArgs {
		build.HashString(h, arg)
	}
	for _, arg := range makeArgs {
		build.HashString(h, arg)
	}
}

// Setup prepares the environment used by the common host tools.
func Setup(ctx build.BuildContext) {
	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	ctx.SetEnv("MAKEFLAGS", "--jobserver-auth=fifo:"+ctx.JobServer())
}

// TargetArgs returns the configure arguments that select a cross compiler for
// target. The compiler comes from the base bundle, so packages only need the
// triplet. An empty target means a native build and returns nil.
//
// The compiler driver name is the GCC convention (<host>-gcc): this helper
// assumes the base bundle installs a cross GCC under exactly that name, and
// does not support a base that provides a different driver, such as clang.
func TargetArgs(target string) []string {
	return CrossArgs(target, "")
}

// CrossArgs returns the configure arguments for a Canadian cross, where the
// program is produced for host but the build runs on build.
//
// The target compiler is the cross driver <host>-gcc, which itself runs on the
// build machine. When build differs from host, configure must be told the build
// triplet and that its helper programs are compiled with the build machine's
// native compiler, which the base bundle installs as "gcc". An empty host
// means a native build and returns nil.
func CrossArgs(host, build string) []string {
	if host == "" {
		return nil
	}
	args := []string{"--host=" + host, "CC=" + host + "-gcc"}
	if build != "" && build != host {
		args = append(args,
			"--build="+build,
			"CC_FOR_BUILD=gcc",
			"BUILD_CC=gcc",
		)
	}
	return args
}

// RemoveLibtoolArchives deletes the libtool .la files installed under output.
//
// A .la file records an absolute libdir. In a cross build that libdir is the
// target /usr/lib, which inside the build container is the build machine's
// library directory, so libtool links host-architecture libraries. Removing the
// archives makes libtool resolve -l<name> through the normal -L search order,
// where the sysroot comes first.
func RemoveLibtoolArchives(ctx build.BuildContext) error {
	return ctx.Run("find", ctx.Output(), "-name", "*.la", "-delete")
}

// Build extracts src and runs its configure script, make and make install.
//
// configureArgs are passed after the configure path. makeArgs are passed to
// both make invocations.
func Build(ctx build.BuildContext, src *source.SourcePkg, configureArgs, makeArgs []string) error {
	path, err := ctx.Input(build.OutputPath(src), "source")
	if err != nil {
		return err
	}

	Setup(ctx)
	if err := ctx.Run(append([]string{filepath.Join(path, "configure")}, configureArgs...)...); err != nil {
		return err
	}
	if err := ctx.Run(append([]string{"make"}, makeArgs...)...); err != nil {
		return err
	}
	return ctx.Run(append(append([]string{"make"}, makeArgs...), "install", "DESTDIR="+ctx.Output())...)
}
