package buildcmd

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/build/exec"
	"github.com/Tnze/TnzeOS/build/source"
	"github.com/Tnze/TnzeOS/compliance"
	"github.com/Tnze/TnzeOS/license"
	"github.com/Tnze/TnzeOS/pkgs/bundles/bootstrap"
)

// Env is the build environment passed to a command after common setup.
type Env struct {
	TargetDir string
	Jobs      uint
	Prebuilts *bootstrap.Bundle
	Sources   *source.SourceManager
}

// Command is implemented by each bundle build command.
type Command interface {
	// Flags registers bundle-specific command line flags.
	Flags(fs *flag.FlagSet)
	// Resolve constructs the package graph and returns the root targets.
	// It runs before source Download so every fetched source is included.
	Resolve(env *Env) ([]build.Pkg, error)
}

// Main parses the command line and runs command, exiting on failure.
func Main(name string, command Command) {
	fs := flag.NewFlagSet(name, flag.ExitOnError)
	opts := BindFlags(fs)
	command.Flags(fs)
	fs.Parse(os.Args[1:])

	SetupLogger(opts.Debug)
	if err := run(opts, command); err != nil {
		slog.Error("Build failed", "command", name, "err", err)
		os.Exit(1)
	}
}

func run(opts *Options, command Command) error {
	if opts.IndexFile == "" {
		opts.IndexFile = filepath.Join(opts.Target, "index.json")
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	prebuilts, err := bootstrap.FromPrebuilts(filepath.Join(opts.Target, "prebuilts"))
	if err != nil {
		return fmt.Errorf("failed to read prebuilts bundle: %w", err)
	}

	var srcOpt source.Option
	if opts.BundleDir != "" {
		srcOpt = source.WithBundle(opts.BundleDir)
	} else {
		srcOpt = source.WithIndex(opts.IndexFile)
	}
	sourceManager, err := source.NewSourceManager(opts.Target, prebuilts, srcOpt)
	if err != nil {
		return fmt.Errorf("failed to create source manager: %w", err)
	}

	env := &Env{
		TargetDir: opts.Target,
		Jobs:      opts.Jobs,
		Prebuilts: prebuilts,
		Sources:   sourceManager,
	}
	targets, err := command.Resolve(env)
	if err != nil {
		return err
	}
	if len(targets) == 0 {
		return errors.New("no build targets")
	}

	if opts.GenBundle != "" {
		hints, err := compliance.CollectHints(targets...)
		if err != nil {
			return fmt.Errorf("collect license hints: %w", err)
		}
		if err := sourceManager.GenerateBundle(ctx, opts.GenBundle); err != nil {
			return fmt.Errorf("generate sources bundle: %w", err)
		}
		if err := compliance.EnrichBundle(opts.GenBundle, license.NewCache(opts.Target), hints); err != nil {
			return fmt.Errorf("generate sources bundle license info: %w", err)
		}
	}

	if err := sourceManager.Download(ctx); err != nil {
		return fmt.Errorf("failed to download source packages: %w", err)
	}

	analyzer, err := compliance.NewAnalyzer(compliance.Options{
		TargetDir: opts.Target,
		BundleDir: opts.BundleDir,
		IndexFile: opts.IndexFile,
	})
	if err != nil {
		return fmt.Errorf("create compliance analyzer: %w", err)
	}
	if err := analyzer.Validate(targets...); err != nil {
		return fmt.Errorf("license validation failed: %w", err)
	}

	return buildTargets(ctx, env, analyzer, targets)
}

func buildTargets(ctx context.Context, env *Env, analyzer *compliance.Analyzer, targets []build.Pkg) (err error) {
	jobServer, err := exec.JobServerFromEnv()
	if err != nil {
		return fmt.Errorf("failed to connect to inherited jobserver: %w", err)
	}
	inherited := jobServer != nil
	if !inherited {
		jobServer, err = exec.NewJobServer()
		if err != nil {
			return fmt.Errorf("failed to create jobserver: %w", err)
		}
	}
	defer func() {
		if cerr := jobServer.Close(); cerr != nil {
			if err == nil {
				err = fmt.Errorf("failed to close jobserver: %w", cerr)
			} else {
				slog.Warn("Failed to close jobserver", "err", cerr)
			}
		}
	}()

	if inherited {
		slog.Info("Using inherited jobserver")
	} else {
		for i := env.Jobs; i > 0; i-- {
			if err := jobServer.Increase('+'); err != nil {
				return fmt.Errorf("failed to put tokens into jobserver: %w", err)
			}
		}
	}

	executor := exec.NewBubbleWrapExecutor(jobServer, env.TargetDir)
	if err := executor.Build(ctx, targets...); err != nil {
		return fmt.Errorf("failed to build targets: %w", err)
	}

	for _, pkg := range targets {
		out, err := executor.OutputPath(pkg)
		if err != nil {
			return fmt.Errorf("failed to resolve output path for %s: %w", pkg.Name(), err)
		}
		legalDir, err := analyzer.ExportLegalInfo(pkg, out)
		if err != nil {
			return fmt.Errorf("failed to export legal info for %s: %w", pkg.Name(), err)
		}
		if sidecar, ok := pkg.(compliance.LegalSidecarPkg); ok && sidecar.LegalSidecar() {
			if err := compliance.InstallLegalSidecar(legalDir, out); err != nil {
				return fmt.Errorf("failed to export legal sidecar for %s: %w", pkg.Name(), err)
			}
		}
		slog.Info("Build success", "pkg", pkg.Name(), "out", out, "legal", legalDir)
	}
	return nil
}
