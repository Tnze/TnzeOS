package a

import "github.com/Tnze/TnzeOS/build"

type Pkg struct {
	Tool      build.Pkg
	Runtime   build.Pkg
	LibC      build.Pkg
	Optional  []build.Pkg
	BuildDeps []build.Pkg
	RunDeps   []build.Pkg
}

func (p *Pkg) BadField(ctx build.BuildContext) error {
	ctx.InstallBuild(p.LibC)
	ctx.InstallSysroot(p.LibC) // want `package p\.LibC is passed to both InstallBuild and InstallSysroot`
	return nil
}

func (p *Pkg) BadFieldReverse(ctx build.BuildContext) error {
	ctx.InstallSysroot(p.LibC)
	ctx.InstallBuild(p.LibC) // want `package p\.LibC is passed to both InstallSysroot and InstallBuild`
	return nil
}

func (p *Pkg) GoodFields(ctx build.BuildContext) error {
	ctx.InstallBuild(p.Tool)
	ctx.InstallSysroot(p.Runtime)
	return nil
}

func (p *Pkg) BadRangeLoop(ctx build.BuildContext) error {
	for _, pkg := range p.Optional {
		ctx.InstallSysroot(pkg)
	}
	for _, pkg := range p.Optional {
		ctx.InstallBuild(pkg) // want `package pkg is passed to both InstallSysroot and InstallBuild`
	}
	return nil
}

func (p *Pkg) GoodRangeLoops(ctx build.BuildContext) error {
	for _, pkg := range p.BuildDeps {
		ctx.InstallBuild(pkg)
	}
	for _, pkg := range p.RunDeps {
		ctx.InstallSysroot(pkg)
	}
	return nil
}

func (p *Pkg) BadLocal(ctx build.BuildContext) error {
	dep := p.Runtime
	ctx.InstallBuild(dep)
	ctx.InstallSysroot(dep) // want `package dep is passed to both InstallBuild and InstallSysroot`
	return nil
}

type other struct{}

func (other) InstallBuild(build.Pkg)   {}
func (other) InstallSysroot(build.Pkg) {}

func (p *Pkg) NotBuildContext(ctx other) error {
	ctx.InstallBuild(p.LibC)
	ctx.InstallSysroot(p.LibC)
	return nil
}
