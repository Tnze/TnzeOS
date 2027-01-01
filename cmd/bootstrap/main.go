package main

import (
	"errors"
	"flag"
	"fmt"
	"runtime"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/cmd/internal/buildcmd"
	"github.com/Tnze/TnzeOS/pkgs/bundles/bootstrap"
)

type command struct {
	arch string
}

func (c *command) Flags(fs *flag.FlagSet) {
	fs.StringVar(&c.arch, "arch", runtime.GOARCH, "The target arch")
}

func (c *command) Resolve(env *buildcmd.Env) ([]build.Pkg, error) {
	targetPkg, err := bootstrap.FromSource(env.Prebuilts, env.Sources, &bootstrap.BundleOptions{
		Arch: c.arch,
	})
	if err != nil {
		return nil, fmt.Errorf("create bootstrap bundle from source: %w", err)
	}

	tarball := &TarballPkg{
		filename: fmt.Sprintf("bootstrap-%s.tar.gz", c.arch),
		bundle:   targetPkg,
	}
	if err := errors.Join(
		build.Assign(&tarball.Tar, env.Prebuilts, "tar"),
		build.Assign(&tarball.Bash, env.Prebuilts, "bash"),
		build.Assign(&tarball.GZip, env.Prebuilts, "gzip"),
	); err != nil {
		return nil, fmt.Errorf("fill dependencies for tarball pkg: %w", err)
	}
	return []build.Pkg{tarball}, nil
}

func main() {
	buildcmd.Main("bootstrap", &command{})
}
