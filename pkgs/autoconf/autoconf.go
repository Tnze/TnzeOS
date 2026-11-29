// Package autoconf contains helpers for packages that use the ubiquitous
// `./configure && make && make install` build flow.
package autoconf

import (
	"path/filepath"
	"strings"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/pkgs/source"
)

// Config returns the part of a package descriptor that describes its
// configure and make flags. Flags affect the output, so they must be hashed.
func Config(configureArgs, makeArgs []string) string {
	parts := []string{strings.Join(configureArgs, " ")}
	if len(makeArgs) > 0 {
		parts = append(parts, strings.Join(makeArgs, " "))
	}
	return strings.Join(parts, "\x00")
}

// Setup prepares the environment used by the common host tools.
func Setup(ctx build.BuildContext) {
	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	ctx.SetEnv("LD_LIBRARY_PATH", "/usr/lib64:/usr/lib")
	ctx.SetEnv("MAKEFLAGS", "--jobserver-auth=fifo:"+ctx.JobServer())
}

// Build extracts src and runs its configure script, make and make install.
//
// configureArgs are passed after the configure path. makeArgs are passed to
// both make invocations.
func Build(ctx build.BuildContext, src *source.SourcePkg, configureArgs, makeArgs []string) error {
	path, err := src.Input(ctx)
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
