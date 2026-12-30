package a

import "github.com/Tnze/TnzeOS/build"

type Pkg struct{}

func (p *Pkg) Bad(ctx build.BuildContext) {
	ctx.SetEnv("LD_LIBRARY_PATH", "/sysroot/usr/lib") // want `setting LD_LIBRARY_PATH in a recipe is forbidden`
}

const libPathEnv = "LD_LIBRARY_PATH"

func (p *Pkg) BadConst(ctx build.BuildContext) {
	ctx.SetEnv(libPathEnv, "/sysroot/usr/lib") // want `setting LD_LIBRARY_PATH in a recipe is forbidden`
}

func (p *Pkg) Good(ctx build.BuildContext) {
	ctx.SetEnv("PATH", "/usr/bin")
	ctx.SetEnv("CFLAGS", "--sysroot=/sysroot")
}

type other struct{}

func (other) SetEnv(name, value string) {}

func (p *Pkg) NotBuildContext(ctx other) {
	ctx.SetEnv("LD_LIBRARY_PATH", "/sysroot/usr/lib")
}
