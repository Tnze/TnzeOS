// Command rpi builds the Raspberry Pi Zero W filesystem images from bundles/rpi.
package main

import (
	"flag"
	"fmt"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/bundles/rpi"
	"github.com/Tnze/TnzeOS/cmd/internal/buildcmd"
)

type command struct{}

func (command) Flags(*flag.FlagSet) {}

func (command) Resolve(env *buildcmd.Env) ([]build.Pkg, error) {
	bundle, err := rpi.FromSource(env.Prebuilts, env.Sources)
	if err != nil {
		return nil, fmt.Errorf("rpi: resolve packages: %w", err)
	}
	return bundle.Images(), nil
}

func main() {
	buildcmd.Main("rpi", command{})
}
