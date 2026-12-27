// Command linuxkernel builds a Linux kernel with the Clang toolchain built
// from source, serving as a harness to test the kernel recipe.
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
	"strings"
	"time"

	"github.com/lmittmann/tint"
	"github.com/mattn/go-isatty"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/build/exec"
	"github.com/Tnze/TnzeOS/build/source"
	"github.com/Tnze/TnzeOS/bundles/bootstrap"
)

var (
	target    = flag.String("target", "target", "The output path")
	arch      = flag.String("arch", runtime.GOARCH, "The target arch")
	jobs      = flag.Uint("j", uint(runtime.NumCPU()), "The concurrent jobs number")
	bundleDir = flag.String("bundle", "", "Use a sources bundle directory instead of the index")
	debug     = flag.Bool("debug", false, "Enable verbose log")

	defconfig          = flag.String("defconfig", "x86_64_defconfig", "Kernel defconfig name")
	configFile         = flag.String("config-file", "", "Path to a complete .config file relative to the target directory")
	modules            = flag.Bool("modules", false, "Build and install loadable kernel modules")
	outOfTreeModuleDir = flag.String("out-of-tree-module", "", "Path to an out-of-tree kernel module source directory")
	configOptions      stringList
)

type stringList []string

func (s *stringList) String() string     { return strings.Join(*s, ",") }
func (s *stringList) Set(v string) error { *s = append(*s, v); return nil }

func init() {
	flag.Var(&configOptions, "config-option", "Extra Kconfig line, e.g. CONFIG_KERNEL_XZ=y (repeatable)")
}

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

	opt := source.Option(source.WithIndex(filepath.Join(*target, "index.json")))
	if *bundleDir != "" {
		opt = source.WithBundle(*bundleDir)
	}

	sourceManager, err := source.NewSourceManager(*target, prebuilts, opt)
	if err != nil {
		slog.Error("Failed to create source manager", "err", err)
		os.Exit(1)
	}

	kernelPkg, err := newKernelPkg(prebuilts, sourceManager, *arch, kernelOptions{
		Defconfig:     *defconfig,
		ConfigFile:    *configFile,
		ConfigOptions: configOptions,
	})
	if err != nil {
		slog.Error("Failed to resolve kernel packages", "err", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	if err := sourceManager.Download(ctx); err != nil {
		slog.Error("Failed to download source packages", "err", err)
		os.Exit(1)
	}

	type buildTarget struct {
		label string
		pkg   build.Pkg
	}
	targets := []buildTarget{{"Kernel image", kernelPkg.Image()}}
	if *modules {
		targets = append(targets, buildTarget{"Kernel modules", kernelPkg.Modules()})
	}
	if *outOfTreeModuleDir != "" {
		moduleSrc := &localDirPkg{Dir: *outOfTreeModuleDir, Base: prebuilts.CoreUtils}
		targets = append(targets, buildTarget{"Out-of-tree modules", kernelPkg.OutOfTreeModules(moduleSrc)})
	}
	pkgs := make([]build.Pkg, len(targets))
	for i := range targets {
		pkgs[i] = targets[i].pkg
	}
	outs, err := run(ctx, pkgs...)
	if err != nil {
		slog.Error("Failed to build kernel", "err", err)
		os.Exit(1)
	}
	for i, target := range targets {
		slog.Info(target.label+" built", "out", outs[i])
	}
}

func run(ctx context.Context, pkgs ...build.Pkg) ([]string, error) {
	jobServer, err := exec.NewJobServer()
	if err != nil {
		return nil, fmt.Errorf("failed to create jobserver: %w", err)
	}

	for i := *jobs; i > 0; i-- {
		if err := jobServer.Increase('+'); err != nil {
			_ = jobServer.Close()
			return nil, fmt.Errorf("failed to put tokens into jobserver: %w", err)
		}
	}

	executor := exec.NewBubbleWrapExecutor(jobServer, *target)
	outs := make([]string, 0, len(pkgs))
	for _, pkg := range pkgs {
		if err := executor.Build(ctx, pkg); err != nil {
			_ = jobServer.Close()
			return nil, err
		}
		out, err := executor.OutputPath(pkg)
		if err != nil {
			_ = jobServer.Close()
			return nil, fmt.Errorf("failed to resolve output path: %w", err)
		}
		outs = append(outs, out)
	}

	if err := jobServer.Close(); err != nil {
		return nil, fmt.Errorf("failed to close jobserver: %w", err)
	}
	return outs, nil
}
