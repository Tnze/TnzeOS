package build

type Pkg interface{}

type BuildContext interface {
	InstallBuild(pkg Pkg)
	InstallSysroot(pkg Pkg)
}
