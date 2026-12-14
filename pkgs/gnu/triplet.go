package gnu

import (
	"runtime"
	"strings"
)

// PlatformTriplets is bundle of platform triplets for autoconf building system.
type PlatformTriplets struct {
	// Build is triplet for the building machine (should be the local machine).
	Build string

	// Host is triplet for the machine that the artifacts runs on.
	Host string

	// Target triplet is only used on the compilers. Indicate the target platform of the compiler.
	Target string
}

func (p *PlatformTriplets) BuildArg() string  { return "--build=" + p.Build }
func (p *PlatformTriplets) HostArg() string   { return "--host=" + p.Host }
func (p *PlatformTriplets) TargetArg() string { return "--target=" + p.Target }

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

// TargetTriplet returns the GNU triplet of a glibc host for arch.
func TargetTriplet(arch string) string {
	var vendor string
	if gnuArch(arch) == "x86_64" {
		vendor = "pc"
	} else {
		vendor = "unknown"
	}
	return gnuArch(arch) + "-" + vendor + "-linux-gnu"
}
