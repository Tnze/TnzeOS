// Command clang builds the Clang toolchain bundle from pkgs/llvm, serving
// as a harness to test that recipe.
package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"time"

	"github.com/lmittmann/tint"
	"github.com/mattn/go-isatty"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/build/exec"
	"github.com/Tnze/TnzeOS/build/source"
	"github.com/Tnze/TnzeOS/bundles/bootstrap"
	"github.com/Tnze/TnzeOS/pkgs/cmake"
	"github.com/Tnze/TnzeOS/pkgs/gnu"
	"github.com/Tnze/TnzeOS/pkgs/gnu/ncurses"
	"github.com/Tnze/TnzeOS/pkgs/llvm"
	"github.com/Tnze/TnzeOS/pkgs/ninja"
	"github.com/Tnze/TnzeOS/pkgs/python"
	"github.com/Tnze/TnzeOS/pkgs/zstd"
)

var (
	target    = flag.String("target", "target", "The output path")
	arch      = flag.String("arch", runtime.GOARCH, "The arch of the produced clang binaries")
	jobs      = flag.Uint("j", uint(runtime.NumCPU()), "The concurrent jobs number")
	indexFile = flag.String("index", filepath.Join("target", "index.json"), "Path of the index.json describing upstream packages")
	bundleDir = flag.String("bundle", "", "Use a sources bundle directory instead of the index")
	debug     = flag.Bool("debug", false, "Enable verbose log")
)

func main() {
	flag.Parse()

	w := os.Stderr
	logLevel := slog.LevelInfo
	if *debug {
		logLevel = slog.LevelDebug
	}
	slog.SetDefault(slog.New(
		tint.NewTextHandler(w, &tint.Options{
			Level:      logLevel,
			TimeFormat: time.Kitchen,
			NoColor:    !isatty.IsTerminal(w.Fd()),
		}),
	))

	prebuilts, err := bootstrap.FromPrebuilts(filepath.Join(*target, "prebuilts"))
	if err != nil {
		slog.Error("Failed to read prebuilts bundle", "err", err)
		os.Exit(1)
	}

	opt := source.Option(source.WithIndex(*indexFile))
	if *bundleDir != "" {
		opt = source.WithBundle(*bundleDir)
	}

	sourceManager, err := source.NewSourceManager(*target, prebuilts, opt)
	if err != nil {
		slog.Error("Failed to create source manager", "err", err)
		os.Exit(1)
	}

	// The clang binaries run on the host; -arch selects an extra backend
	// to enable so the same clang also targets that architecture.
	host := gnu.TargetTriplet(runtime.GOARCH)
	targetTriplet := gnu.TargetTriplet(*arch)
	triplets := gnu.PlatformTriplets{Build: host, Host: host, Target: targetTriplet}
	hostTriplets := gnu.PlatformTriplets{Build: host, Host: host, Target: host}

	hostPython, err := python.FromSource(prebuilts, prebuilts, sourceManager, hostTriplets)
	if err != nil {
		slog.Error("Failed to create host python package from source", "err", err)
		os.Exit(1)
	}
	hostZstd, err := zstd.FromSource(prebuilts, prebuilts, sourceManager, hostTriplets)
	if err != nil {
		slog.Error("Failed to create host zstd package from source", "err", err)
		os.Exit(1)
	}
	hostNcurses, err := ncurses.FromSource(prebuilts, prebuilts, sourceManager, hostTriplets)
	if err != nil {
		slog.Error("Failed to create host ncurses package from source", "err", err)
		os.Exit(1)
	}

	// Clang is configured with CMake and built with Ninja. Neither ships as a
	// prebuilt, so build them for the host from source with the prebuilt native
	// toolchain and offer them (plus the prebuilts) as clang's build-provider.
	// ninja's recipe needs cmake, so cmake is put in front of its provider.
	cmakePkg, err := cmake.FromSource(prebuilts, prebuilts, sourceManager, triplets)
	if err != nil {
		slog.Error("Failed to create cmake package from source", "err", err)
		os.Exit(1)
	}

	ninjaPkg, err := ninja.FromSource(
		build.MultiProvider{build.SimpleProvider{cmakePkg}, prebuilts},
		prebuilts, sourceManager, triplets)
	if err != nil {
		slog.Error("Failed to create ninja package from source", "err", err)
		os.Exit(1)
	}

	clangPkg, err := llvm.FromSource(
		build.MultiProvider{build.SimpleProvider{cmakePkg, ninjaPkg, hostPython}, prebuilts},
		build.MultiProvider{build.SimpleProvider{hostZstd, hostNcurses}, prebuilts},
		sourceManager, triplets)
	if err != nil {
		slog.Error("Failed to create clang package from source", "err", err)
		os.Exit(1)
	}

	tc, ok := clangPkg.LookupToolchain(targetTriplet)
	if !ok {
		slog.Error("Clang bundle does not provide the requested target", "triple", targetTriplet)
		os.Exit(1)
	}
	slog.Info("Clang toolchain resolved",
		"triple", tc.Triple, "CC", tc.CC, "AR", tc.AR,
		"CFLAGS", tc.CFLAGS, "LDFLAGS", tc.LDFLAGS)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	if err := sourceManager.Download(ctx); err != nil {
		slog.Error("Failed to download source packages", "err", err)
		os.Exit(1)
	}

	if out, err := run(ctx, clangPkg); err != nil {
		slog.Error("Failed to build clang", "err", err)
		os.Exit(1)
	} else {
		slog.Info("Build success", "out", out)
	}
}

func run(ctx context.Context, pkg build.Pkg) (string, error) {
	jobServer, err := exec.NewJobServer()
	if err != nil {
		return "", fmt.Errorf("failed to create jobserver: %w", err)
	}

	for i := *jobs; i > 0; i-- {
		if err := jobServer.Increase('+'); err != nil {
			return "", fmt.Errorf("failed to put tokens into jobserver: %w", err)
		}
	}

	executor := exec.NewBubbleWrapExecutor(jobServer, *target)
	if err := executor.Build(ctx, pkg); err != nil {
		_ = jobServer.Close()
		return "", err
	}

	if err := jobServer.Close(); err != nil {
		return "", fmt.Errorf("failed to close jobserver: %w", err)
	}

	out, err := executor.OutputPath(pkg)
	if err != nil {
		return "", fmt.Errorf("failed to resolve output path: %w", err)
	}
	return out, nil
}
