package bootstrap

import (
	"github.com/Tnze/TnzeOS/build"
)

func NewCCPkg(pkg build.Pkg, name string) build.CCPkg {
	return &ccPkg{Pkg: pkg, CCName: name}
}

type ccPkg struct {
	build.Pkg
	CCName string
}

// CC implements [build.CCPkg]
func (c *ccPkg) CC() string { return c.CCName }

func NewPythonPkg(pkg build.Pkg, name string) build.PythonPkg {
	return &pyPkg{Pkg: pkg, PythonName: name}
}

type pyPkg struct {
	build.Pkg
	PythonName string
}

// Python implements [build.PythonPkg]
func (p *pyPkg) Python() string { return p.PythonName }
