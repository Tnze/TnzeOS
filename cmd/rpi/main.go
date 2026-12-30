// Command rpi builds the Raspberry Pi Zero W boot artifacts from bundles/rpi.
package main

import (
	"flag"
	"fmt"

	"github.com/Tnze/TnzeOS/bundles/rpi"
	"github.com/Tnze/TnzeOS/cmd/internal/buildcmd"
)

type command struct{}

func (command) Flags(*flag.FlagSet) {}

func (command) Resolve(env *buildcmd.Env) ([]buildcmd.Target, error) {
	bundle, err := rpi.FromSource(env.Prebuilts, env.Sources)
	if err != nil {
		return nil, fmt.Errorf("rpi: resolve packages: %w", err)
	}
	images := bundle.Images()
	targets := make([]buildcmd.Target, len(images))
	for i, pkg := range images {
		targets[i] = buildcmd.Target{Pkg: pkg}
	}
	return targets, nil
}

func main() {
	buildcmd.Main("rpi", command{})
}
