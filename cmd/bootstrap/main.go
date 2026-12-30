package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"runtime"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/bundles/bootstrap"
	"github.com/Tnze/TnzeOS/cmd/internal/buildcmd"
)

type command struct {
	arch      string
	genBundle string
}

func (c *command) Flags(fs *flag.FlagSet) {
	fs.StringVar(&c.arch, "arch", runtime.GOARCH, "The target arch")
	fs.StringVar(&c.genBundle, "gen-bundle", "", "Generate a sources bundle into this directory (empty to skip)")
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

func (c *command) BeforeDownload(ctx context.Context, env *buildcmd.Env) error {
	if c.genBundle == "" {
		return nil
	}
	if err := env.Sources.GenerateBundle(ctx, c.genBundle); err != nil {
		return fmt.Errorf("generate sources bundle: %w", err)
	}
	return nil
}

func main() {
	buildcmd.Main("bootstrap", &command{})
}
