package bootstrap

import (
	"runtime"
	"strings"
	"testing"

	"github.com/Tnze/TnzeOS/bundles/common"
)

func TestNew(t *testing.T) {
	pubs, err := New(common.Prebuilt(), Options{})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	checkPublications(t, pubs)
}

func TestArchInfo(t *testing.T) {
	tests := []struct {
		name       string
		wantName   string
		wantGNU    string
		wantKernel string
		wantLibDir string
	}{
		{"", runtime.GOARCH, "", "", ""},
		{"amd64", "amd64", "x86_64", "x86", "/usr/lib64"},
		{"x86_64", "amd64", "x86_64", "x86", "/usr/lib64"},
		{"x86", "amd64", "x86_64", "x86", "/usr/lib64"},
		{"arm64", "arm64", "aarch64", "arm64", "/usr/lib"},
		{"aarch64", "arm64", "aarch64", "arm64", "/usr/lib"},
		{"riscv64", "riscv64", "riscv64", "riscv", "/usr/lib"},
	}
	for _, tt := range tests {
		arch, err := ArchInfo(tt.name)
		if err != nil {
			t.Errorf("ArchInfo(%q): %v", tt.name, err)
			continue
		}
		if tt.name == "" {
			// The default is the current Go architecture; its kernel and libdir
			// mappings are covered by the named cases above.
			if arch.Name != runtime.GOARCH {
				t.Errorf("ArchInfo(\"\").Name = %q, want %q", arch.Name, runtime.GOARCH)
			}
			continue
		}
		if arch.Name != tt.wantName || arch.GNUName != tt.wantGNU ||
			arch.KernelArch != tt.wantKernel || arch.LibDir != tt.wantLibDir {
			t.Errorf("ArchInfo(%q) = %+v, want %s %s %s %s",
				tt.name, arch, tt.wantName, tt.wantGNU, tt.wantKernel, tt.wantLibDir)
		}
	}
	if _, err := ArchInfo("mips64"); err == nil {
		t.Fatal("ArchInfo accepted an unsupported architecture")
	}
}

func TestNewArch(t *testing.T) {
	tests := []struct {
		arch       string
		kernelArch string
		libDir     string
	}{
		{"amd64", "x86", "/usr/lib64"},
		{"aarch64", "arm64", "/usr/lib"},
		{"riscv64", "riscv", "/usr/lib"},
	}
	for _, tt := range tests {
		pubs, err := New(common.Prebuilt(), Options{Arch: tt.arch})
		if err != nil {
			t.Fatalf("New(%s): %v", tt.arch, err)
		}
		var headers, glibc *Publication
		for i := range pubs {
			switch pubs[i].Built.Descriptor().Name {
			case "linux-headers":
				headers = &pubs[i]
			case "glibc":
				glibc = &pubs[i]
			}
		}
		if headers == nil || glibc == nil {
			t.Fatalf("New(%s): missing headers or glibc publication", tt.arch)
		}
		if got := headers.Built.Descriptor().Config; got != tt.kernelArch {
			t.Errorf("%s kernel arch = %q, want %q", tt.arch, got, tt.kernelArch)
		}
		if got := glibc.Built.Descriptor().Config; !strings.Contains(got, tt.libDir) {
			t.Errorf("%s glibc config = %q, want libdir %q", tt.arch, got, tt.libDir)
		}
	}
}

func TestBuildArch(t *testing.T) {
	tests := map[string]string{
		"x86_64-pc-linux-gnu": "x86_64",
		"aarch64-linux-gnu":   "aarch64",
		"riscv64-linux-gnu":   "riscv64",
		"mips-linux-gnu":      "",
	}
	for triplet, want := range tests {
		if got := BuildArch(triplet); got != want {
			t.Errorf("BuildArch(%q) = %q, want %q", triplet, got, want)
		}
	}
}

func TestBuildTriplet(t *testing.T) {
	tests := map[string]string{
		"x86_64":  "x86_64-pc-linux-gnu",
		"i686":    "i686-pc-linux-gnu",
		"aarch64": "aarch64-unknown-linux-gnu",
	}
	for arch, want := range tests {
		if got := BuildTriplet(arch); got != want {
			t.Errorf("BuildTriplet(%q) = %q, want %q", arch, got, want)
		}
	}
}

func TestNewCross(t *testing.T) {
	pubs, err := New(common.Prebuilt(), Options{Arch: "aarch64", Build: "x86_64-pc-linux-gnu"})
	if err != nil {
		t.Fatalf("New(cross): %v", err)
	}
	checkPublications(t, pubs)

	byName := make(map[string]Publication, len(pubs))
	for _, p := range pubs {
		byName[p.Built.Descriptor().Name] = p
	}

	headers := byName["linux-headers"].Built.Descriptor()
	if headers.Config != "arm64" {
		t.Errorf("linux-headers config = %q, want arm64", headers.Config)
	}
	glibc := byName["glibc"].Built.Descriptor()
	if !strings.Contains(glibc.Config, "aarch64-linux-gnu") ||
		!strings.Contains(glibc.Config, "x86_64-pc-linux-gnu") {
		t.Errorf("glibc config = %q, want the aarch64 cross build", glibc.Config)
	}
	binutils := byName["binutils"].Built.Descriptor()
	if !strings.Contains(binutils.Config, "aarch64-linux-gnu") ||
		!strings.Contains(binutils.Config, "x86_64-pc-linux-gnu") {
		t.Errorf("binutils config = %q, want a Canadian cross", binutils.Config)
	}
	gccDesc := byName["gcc"].Built.Descriptor()
	if !strings.Contains(gccDesc.Config, "aarch64-linux-gnu") ||
		!strings.Contains(gccDesc.Config, "x86_64-pc-linux-gnu") {
		t.Errorf("gcc config = %q, want a Canadian cross", gccDesc.Config)
	}
}

func checkPublications(t *testing.T, pubs []Publication) {
	t.Helper()
	if len(pubs) == 0 {
		t.Fatal("bundle has no publications")
	}
	for _, p := range pubs {
		if p.Built == nil || p.As == nil {
			t.Fatalf("incomplete publication: %+v", p)
		}
	}
}
