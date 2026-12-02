// Build a bootable aarch64 Linux rootfs with glibc and s6, then pack it as a
// tar or erofs image.
package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/build/exec"
	"github.com/Tnze/TnzeOS/bundles/base"
	"github.com/Tnze/TnzeOS/bundles/common"
)

func main() {
	slog.SetLogLoggerLevel(slog.LevelInfo)

	targetDir := flag.String("target", "target", "target directory")
	jobs := flag.Int("j", runtime.NumCPU(), "number of parallel build jobs")
	triplet := flag.String("triplet", defaultTriplet, "GNU triplet of the target")
	arch := flag.String("arch", defaultArch, "kernel arch name used for headers")
	buildTriplet := flag.String("build", defaultBuild, "GNU triplet of the build machine")
	libc := flag.String("libc", string(base.GLibC), "target C library: glibc or musl")
	initName := flag.String("init", "s6", "init system: s6")
	format := flag.String("format", "tar.gz", "archive format: tar, tar.gz or erofs")
	flag.Parse()

	if *jobs < 1 {
		slog.Error("-j must be at least 1", "j", *jobs)
		os.Exit(2)
	}
	switch *format {
	case "tar", "tar.gz", "erofs":
	default:
		slog.Error("unknown -format; want tar, tar.gz or erofs", "format", *format)
		os.Exit(2)
	}

	pkg, err := newRootfs(common.Prebuilt(), rootfsOptions{
		Triplet:      *triplet,
		KernelArch:   *arch,
		BuildTriplet: *buildTriplet,
		LibC:         base.Kind(*libc),
		Init:         *initName,
	})
	if err != nil {
		slog.Error("Failed to prepare rootfs packages", "err", err)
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

	slog.Info("Building rootfs", "triplet", *triplet, "libc", *libc, "init", *initName)
	if err := executor.Build(context.Background(), pkg); err != nil {
		slog.Error("Failed to build rootfs", "err", err)
		os.Exit(1)
	}

	src := filepath.Join(*targetDir, build.OutputPath(pkg))
	name := rootfsArchiveName(*triplet, *libc, *initName)
	dst, err := packRootfs(src, filepath.Join(*targetDir, "images"), name, *format)
	if err != nil {
		slog.Error("Failed to pack rootfs", "err", err)
		os.Exit(1)
	}
	slog.Info("Rootfs built", "tree", src, "archive", dst)
}

// rootfsArchiveName builds a filename-safe archive base name.
func rootfsArchiveName(triplet, libc, initName string) string {
	replacer := strings.NewReplacer("/", "-", " ", "-")
	return fmt.Sprintf("rootfs-%s-%s-%s", replacer.Replace(triplet), libc, initName)
}
