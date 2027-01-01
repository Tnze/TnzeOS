package linux

import "runtime"

// ArchName maps a Go architecture name or a common alias to the kernel
// architecture name understood by the kernel build system.
//
// An empty name maps to the kernel architecture of the host. Names that are
// already kernel architecture names, for example "x86", "arm64" or "riscv",
// are returned unchanged.
func ArchName(arch string) string {
	if arch == "" {
		arch = runtime.GOARCH
	}
	switch arch {
	case "386", "amd64":
		return "x86"
	case "arm":
		return "arm"
	case "arm64":
		return "arm64"
	case "mips", "mipsle", "mips64", "mips64le":
		return "mips"
	case "ppc64", "ppc64le":
		return "powerpc"
	case "riscv64":
		return "riscv"
	case "s390x":
		return "s390"
	case "loong64":
		return "loongarch"
	case "sparc64":
		return "sparc"
	default:
		return arch
	}
}
