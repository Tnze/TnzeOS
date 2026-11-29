// Build the host prebuilt packages from source and publish them as tarballs.
package main

import (
	"context"
	"flag"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/build/exec"
	"github.com/Tnze/TnzeOS/bundles/bootstrap"
	"github.com/Tnze/TnzeOS/bundles/common"
)

func main() {
	slog.SetLogLoggerLevel(slog.LevelInfo)

	targetDir := flag.String("target", "target", "target directory")
	jobs := flag.Int("j", runtime.NumCPU(), "number of parallel build jobs")
	flag.Parse()
	if *jobs < 1 {
		slog.Error("-j must be at least 1", "j", *jobs)
		os.Exit(2)
	}

	prebuilts := common.Prebuilt()
	pubs, err := bootstrap.New(prebuilts)
	if err != nil {
		slog.Error("Failed to prepare bootstrap packages", "err", err)
		os.Exit(1)
	}

	items := make([]Item, 0, len(pubs))
	for _, p := range pubs {
		items = append(items, Item{Built: p.Built, As: p.As})
	}
	pack := &PackPkg{Packages: items, Name: "bootstrap"}
	if err := build.Fill(pack, prebuilts); err != nil {
		slog.Error("Failed to prepare pack package", "err", err)
		os.Exit(1)
	}

	j, err := exec.NewJobServer()
	if err != nil {
		slog.Error("Failed to create job server", "err", err)
		os.Exit(1)
	}
	for i := 0; i < *jobs; i++ {
		j.Increase('+')
	}

	executor := exec.NewBubbleWrapExecutor(j, *targetDir)

	slog.Info("Building and packing bootstrap packages", "count", len(pack.Packages))
	if err := executor.Build(context.Background(), pack); err != nil {
		slog.Error("Failed to build bootstrap packages", "err", err)
		os.Exit(1)
	}

	archive := filepath.Join(*targetDir, "out", build.FullName(pack), pack.Name+".tar.gz")
	slog.Info("Packed prebuilts", "archive", archive, "count", len(pack.Packages))
}
