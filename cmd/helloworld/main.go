// Run the helloworld smoke test.
package main

import (
	"context"
	"log/slog"
	"os"
	"runtime"

	"github.com/Tnze/TnzeOS/build/exec"
	"github.com/Tnze/TnzeOS/bundles/common"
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

	pkg, err := newHelloWorld(common.Prebuilt())
	if err != nil {
		slog.Error("Failed to prepare package", "err", err)
		os.Exit(1)
	}

	e := exec.NewBubbleWrapExecutor(j, "target")
	if err := e.Build(context.Background(), pkg); err != nil {
		slog.Error("Build package error", "err", err)
		os.Exit(1)
	}
}
