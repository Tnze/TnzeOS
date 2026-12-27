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
	"github.com/Tnze/TnzeOS/pkgs/gnu"
	"github.com/Tnze/TnzeOS/pkgs/gnu/autoconf"
	"github.com/Tnze/TnzeOS/pkgs/gnu/automake"
	"github.com/Tnze/TnzeOS/pkgs/gnu/libtool"
	erofsutils "github.com/Tnze/TnzeOS/pkgs/linux/erofs-utils"
	"github.com/Tnze/TnzeOS/pkgs/perl"
	"github.com/Tnze/TnzeOS/pkgs/pkgconf"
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

	host := gnu.TargetTriplet(runtime.GOARCH)
	targetTriplet := gnu.TargetTriplet(*arch)
	triplets := gnu.PlatformTriplets{Build: host, Host: host, Target: targetTriplet}
	hostTriplets := gnu.PlatformTriplets{Build: host, Host: host, Target: host}

	perl, err := perl.FromSource(prebuilts, prebuilts, sourceManager, hostTriplets)
	if err != nil {
		slog.Error("Failed to resolve perl", "err", err)
		os.Exit(1)
	}

	autoconfPkg, err := autoconf.FromSource(
		build.MultiProvider{prebuilts, build.SimpleProvider{perl}},
		prebuilts, sourceManager, hostTriplets,
	)
	if err != nil {
		slog.Error("Failed to resolve autoconf", "err", err)
		os.Exit(1)
	}

	automakePkg, err := automake.FromSource(
		build.MultiProvider{prebuilts, build.SimpleProvider{perl, autoconfPkg}},
		prebuilts, sourceManager, hostTriplets,
	)
	if err != nil {
		slog.Error("Failed to resolve automake", "err", err)
		os.Exit(1)
	}

	libtoolPkg, err := libtool.FromSource(prebuilts, prebuilts, sourceManager, hostTriplets)
	if err != nil {
		slog.Error("Failed to resolve libtool", "err", err)
		os.Exit(1)
	}

	pkgconfPkg, err := pkgconf.FromSource(prebuilts, prebuilts, sourceManager, hostTriplets)
	if err != nil {
		slog.Error("Failed to resolve pkgconf", "err", err)
		os.Exit(1)
	}

	erofsUtilsPkg, err := erofsutils.FromSource(
		build.MultiProvider{
			prebuilts,
			build.SimpleProvider{autoconfPkg, automakePkg, libtoolPkg, pkgconfPkg},
		},
		prebuilts,
		sourceManager,
		triplets,
	)
	if err != nil {
		slog.Error("Failed to resolve erofs-utils", "err", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	if err := sourceManager.Download(ctx); err != nil {
		slog.Error("Failed to download source packages", "err", err)
		os.Exit(1)
	}

	if out, err := run(ctx, erofsUtilsPkg); err != nil {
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
