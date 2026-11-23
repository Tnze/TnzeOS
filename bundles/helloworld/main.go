package main

import (
	"context"
	"log/slog"
	"os"
	"runtime"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/build/exec"
	"github.com/Tnze/TnzeOS/pkgs/prebuilt"
)

func main() {
	slog.SetLogLoggerLevel(slog.LevelDebug)

	j, err := exec.NewJobServer()
	if err != nil {
		slog.Error("Failed to create job server", "err", err)
		os.Exit(1)
	}
	for i := 0; i < runtime.NumCPU(); i++ {
		j.Increase('+')
	}

	e := exec.NewBubbleWrapExecutor(j, "target")
	if err := e.Build(context.Background(), helloWorldPkg()); err != nil {
		slog.Error("Build package error", "err", err)
		os.Exit(1)
	}
}

func helloWorldPkg() build.Pkg {
	glibc := &prebuilt.PrebuiltPkg{
		Name:    "glibc",
		Version: "2.44",
	}
	coreutils := &prebuilt.PrebuiltPkg{
		Name:    "coreutils",
		Version: "9.12",
		RuntimeDeps: []build.Pkg{
			glibc,
		},
	}
	return &HelloWorldPkg{
		CoreUtils: coreutils,
	}
}

type HelloWorldPkg struct {
	CoreUtils build.Pkg `dep-type:"build" dep-name:"coreutils"`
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
