// Command rpi builds Raspberry Pi filesystem images from pkgs/bundles/rpi.
package main

import (
	"flag"
	"fmt"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/cmd/internal/buildcmd"
	"github.com/Tnze/TnzeOS/pkgs/bundles/rpi"
)

type command struct {
	variant string
}

func (c *command) Flags(fs *flag.FlagSet) {
	fs.StringVar(&c.variant, "variant", rpi.VariantARMHF,
		"The target variant ("+rpi.VariantARMHF+", "+rpi.VariantARM64+")")
}

func (c *command) Resolve(env *buildcmd.Env) ([]build.Pkg, error) {
	bundle, err := rpi.FromSource(env.Prebuilts, env.Sources, c.variant)
	if err != nil {
		return nil, fmt.Errorf("rpi: resolve packages: %w", err)
	}
	return bundle.Images(), nil
}

func main() {
	buildcmd.Main("rpi", &command{})
}
