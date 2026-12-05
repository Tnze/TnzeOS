package bootstrap

import (
	"runtime"
	"strings"
)

// gnuArch maps Go architecture names and the aliases accepted by -arch to the
// GNU architecture name used in triplets.
func gnuArch(arch string) string {
	if arch == "" {
		arch = runtime.GOARCH
	}
	switch strings.ToLower(arch) {
	case "amd64", "x86_64", "x86-64", "x86":
		return "x86_64"
	case "arm64", "aarch64":
		return "aarch64"
	case "riscv64", "riscv":
		return "riscv64"
	case "386", "i386", "i686":
		return "i686"
	case "arm":
		return "arm"
	default:
		return arch
	}
}

// targetTriplet returns the GNU triplet of a glibc host for arch.
func targetTriplet(arch string) string {
	return gnuArch(arch) + "-linux-gnu"
}

// buildTriplet returns the GNU triplet of the machine running the build.
func buildTriplet() string {
	switch gnu := gnuArch(runtime.GOARCH); gnu {
	case "x86_64", "i686":
		return gnu + "-pc-linux-gnu"
	default:
		return gnu + "-unknown-linux-gnu"
	}
}
