package gnu

import (
	"runtime"
	"strings"
)

// PlatformTriplets groups the platform triplets used by the autoconf build system.
type PlatformTriplets struct {
	// Build is triplet for the building machine (should be the local machine).
	Build string

	// Host is triplet for the machine that the artifacts runs on.
	Host string

	// Target is the triplet compilers produce code for (--target). Non-compiler packages generally ignore it.
	Target string
}

func (p PlatformTriplets) HostRunnable() bool {
	return p.Build == "" || p.Host == p.Build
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
//
// Only x86_64 gets the "pc" vendor: the GNU config scripts recognize
// "x86_64-pc-linux-gnu" but not "x86_64-unknown-linux-gnu", while every
// other architecture accepts "unknown" (and distros use "-linux-gnu" bare
// triplets like "aarch64-linux-gnu", which autoconf scripts also accept).
func TargetTriplet(arch string) string {
	if gnuArch(arch) == "x86_64" {
		return "x86_64-pc-linux-gnu"
	}
	if gnuArch(arch) == "arm" {
		return "arm-linux-gnueabihf"
	}
	return gnuArch(arch) + "-linux-gnu"
}
