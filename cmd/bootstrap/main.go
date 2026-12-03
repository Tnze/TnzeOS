// Build the host prebuilt packages from source and publish them as tarballs.
package main

import (
	"context"
	"debug/elf"
	"flag"
	"fmt"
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
	archName := flag.String("arch", runtime.GOARCH, "host architecture to bootstrap: amd64, arm64, riscv64 (aliases: x86, x86_64, aarch64, riscv)")
	buildFlag := flag.String("build", "", "GNU triplet of the build machine; defaults to the architecture of the prebuilt tools, so a Canadian cross needs no flag")
	flag.Parse()
	if *jobs < 1 {
		slog.Error("-j must be at least 1", "j", *jobs)
		os.Exit(2)
	}

	arch, err := bootstrap.ArchInfo(*archName)
	if err != nil {
		slog.Error("Unknown -arch", "arch", *archName, "err", err)
		os.Exit(2)
	}

	prebuilts := common.Prebuilt()

	// The prebuilt tools are what run configure and make, so the machine they
	// run on is the build machine. Deriving it from them means -build is only
	// needed to override the generated GNU triplet: a Canadian cross happens
	// automatically whenever the prebuilt set targets a different architecture
	// than -arch.
	prebuiltGNU, err := detectPrebuiltArch(*targetDir, prebuilts)
	if err != nil {
		slog.Error("Failed to inspect prebuilt host tools", "err", err)
		os.Exit(2)
	}
	buildTriplet := *buildFlag
	if buildTriplet == "" {
		buildTriplet = bootstrap.BuildTriplet(prebuiltGNU)
	} else {
		got := bootstrap.BuildArch(buildTriplet)
		if got == "" {
			slog.Error("Unknown -build architecture", "build", buildTriplet)
			os.Exit(2)
		}
		if got != prebuiltGNU {
			slog.Error("Prebuilt host tools do not match -build", "prebuilt", prebuiltGNU, "build", buildTriplet)
			os.Exit(2)
		}
	}

	pubs, err := bootstrap.New(prebuilts, bootstrap.Options{Arch: arch.Name, Build: buildTriplet})
	if err != nil {
		slog.Error("Failed to prepare bootstrap packages", "err", err)
		os.Exit(1)
	}

	items := make([]Item, 0, len(pubs))
	for _, p := range pubs {
		items = append(items, Item{Built: p.Built, As: p.As})
	}
	pack := &PackPkg{Packages: items, Name: "bootstrap-" + arch.GNUName}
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

	slog.Info("Building and packing bootstrap packages", "arch", arch.GNUName, "build", buildTriplet, "kernel-arch", arch.KernelArch, "count", len(pack.Packages))
	if err := executor.Build(context.Background(), pack); err != nil {
		slog.Error("Failed to build bootstrap packages", "err", err)
		os.Exit(1)
	}

	archive := filepath.Join(*targetDir, "out", build.FullName(pack), pack.archiveName()+".tar.gz")
	slog.Info("Packed prebuilts", "arch", arch.GNUName, "archive", archive, "count", len(pack.Packages))
}

// detectPrebuiltArch returns the GNU architecture of the prebuilt host tools,
// read from the prebuilt gcc. Those tools run configure and make, so this is
// the build machine's architecture.
func detectPrebuiltArch(targetDir string, prebuilts *common.HostPrebuiltPkgs) (string, error) {
	path := filepath.Join(targetDir, build.OutputPath(&prebuilts.GCC), "usr", "bin", "gcc")
	f, err := elf.Open(path)
	if err != nil {
		return "", fmt.Errorf("inspect %s: %w", path, err)
	}
	defer f.Close()

	switch f.Machine {
	case elf.EM_X86_64:
		return "x86_64", nil
	case elf.EM_AARCH64:
		return "aarch64", nil
	case elf.EM_RISCV:
		return "riscv64", nil
	case elf.EM_386:
		return "i686", nil
	case elf.EM_ARM:
		return "arm", nil
	default:
		return "", fmt.Errorf("%s has unsupported ELF machine %v", path, f.Machine)
	}
}
