package gmp

import (
	"fmt"
	"path/filepath"

	"github.com/Tnze/TnzeOS/desc"
)

const Version = "6.3.0"

var download = fmt.Sprintf("https://gmplib.org/download/gmp/gmp-%s.tar.xz", Version)

func BuildGMP(env any, gccPkg, tarPkg any) desc.Artifacts {
	tarball := Download(download)
	source := NewArtifacts()
	env.WithPackage(tarPkg).
		WithSource("/src", tarball).
		Bind("/out", source).
		ChangeDir("/out").
		Execute("tar", "-xvf", filepath.Join("/src", tarball.FileName()))
	working := NewArtifacts()
	artifacts := NewArtifacts()
	env.WithPackage(gccPkg).
		WithSource("/src", source).
		Bind("/build", working).
		Bind("/out", artifacts).
		ChangeDir("/build").
		Execute("/src/configure").
		Execute("make").
		Execute("make", "install", "DESTDIR=/out/")
	return artifacts
}
