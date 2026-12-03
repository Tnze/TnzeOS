package bootstrap

import (
	"fmt"
	"runtime"
	"strings"
)

// Arch describes the architecture-specific settings used to bootstrap a host.
type Arch struct {
	// Name is the canonical Go architecture name, e.g. "amd64" or "arm64".
	Name string
	// GNUName is the familiar GNU/Linux name, e.g. "x86_64" or "aarch64".
	GNUName string
	// KernelArch is the kernel arch name used to install kernel headers.
	KernelArch string
	// LibDir is where glibc installs its shared libraries and dynamic loader.
	LibDir string
}

// Triplet returns the GNU triplet of a glibc host for the architecture, for
// example "aarch64-linux-gnu".
func (a Arch) Triplet() string {
	return a.GNUName + "-linux-gnu"
}

// BuildTriplet returns a GNU triplet for a build machine with the given GNU
// architecture name. config.sub canonicalizes the vendor, so this only needs to
// be close enough; the exact spelling can be overridden with -build.
func BuildTriplet(gnuName string) string {
	switch gnuName {
	case "x86_64", "i686":
		return gnuName + "-pc-linux-gnu"
	default:
		return gnuName + "-unknown-linux-gnu"
	}
}

// BuildArch returns the GNU architecture name at the front of a triplet, for
// example "x86_64" for "x86_64-pc-linux-gnu", or "" when the triplet does not
// start with a known architecture.
func BuildArch(triplet string) string {
	first, _, _ := strings.Cut(triplet, "-")
	arch, err := ArchInfo(first)
	if err != nil {
		return ""
	}
	return arch.GNUName
}

// ArchInfo maps an architecture name to the settings of a bootstrap host.
// It accepts Go names (amd64, arm64, riscv64) and the aliases commonly used by
// the rest of the commands (x86, x86_64, aarch64, riscv). An empty name means
// the architecture this command is running on.
func ArchInfo(name string) (Arch, error) {
	if name == "" {
		name = runtime.GOARCH
	}
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "amd64", "x86_64", "x86-64", "x86":
		return Arch{Name: "amd64", GNUName: "x86_64", KernelArch: "x86", LibDir: "/usr/lib64"}, nil
	case "arm64", "aarch64":
		return Arch{Name: "arm64", GNUName: "aarch64", KernelArch: "arm64", LibDir: "/usr/lib"}, nil
	case "riscv64", "riscv":
		return Arch{Name: "riscv64", GNUName: "riscv64", KernelArch: "riscv", LibDir: "/usr/lib"}, nil
	case "386", "i386", "i686":
		return Arch{Name: "386", GNUName: "i686", KernelArch: "x86", LibDir: "/usr/lib"}, nil
	case "arm":
		return Arch{Name: "arm", GNUName: "arm", KernelArch: "arm", LibDir: "/usr/lib"}, nil
	default:
		return Arch{}, fmt.Errorf("bootstrap: unsupported architecture %q", name)
	}
}
