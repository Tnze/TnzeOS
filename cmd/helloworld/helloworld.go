package main

import (
	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/bundles/common"
)

// HelloWorldPkg is a minimal package used to smoke-test a bundle.
type HelloWorldPkg struct {
	Base build.Pkg `dep-type:"build" dep-name:"base"`
}

// Descriptor implements [build.Pkg].
func (h *HelloWorldPkg) Descriptor() *build.PkgDesc {
	return build.Descriptor("helloworld", "1.0.0", build.CategoryDefault, h)
}

// Evaluate implements [build.Pkg].
func (h *HelloWorldPkg) Evaluate(ctx build.BuildContext) error {
	ctx.SetEnv("PATH", "/usr/sbin:/usr/bin:/sbin:/bin")
	return ctx.Run("echo", "hello, world")
}

var _ build.Pkg = (*HelloWorldPkg)(nil)

func newHelloWorld(prebuilts *common.HostPrebuiltPkgs) (*HelloWorldPkg, error) {
	pkg := &HelloWorldPkg{}
	if err := build.Fill(pkg, prebuilts); err != nil {
		return nil, err
	}
	return pkg, nil
}
