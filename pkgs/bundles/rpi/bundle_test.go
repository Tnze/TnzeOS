package rpi

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Tnze/TnzeOS/build/source"
	"github.com/Tnze/TnzeOS/index"
	"github.com/Tnze/TnzeOS/pkgs/bundles/bootstrap"
)

func TestFromSource(t *testing.T) {
	prebuiltDir := filepath.Join("..", "..", "target", "prebuilts")
	if _, err := os.Stat(prebuiltDir); err != nil {
		t.Skip("prebuilts not available")
	}
	prebuilts, err := bootstrap.FromPrebuilts(prebuiltDir)
	if err != nil {
		t.Skipf("prebuilts not available: %v", err)
	}

	pkgs := []struct {
		name    string
		version string
	}{
		{"binutils", "2.47"},
		{"gcc", "16.2.0"},
		{"cmake", "4.5.1"},
		{"ninja", "1.13.2"},
		{"llvm-project", "21.1.0"},
		{"pkgconf", "3.0.11"},
		{"perl", "5.44.0"},
		{"flex", "2.6.4"},
		{"bc", "1.08.2"},
		{"elfutils", "0.197"},
		{"linux", "7.4"},
		{"raspi-firmware", "1.20250814"},
		{"cpio", "2.15"},
		{"dosfstools", "4.2"},
		{"mtools", "4.0.50"},
		{"Python", "3.15.2"},
		{"zstd", "1.6.0"},
		{"zlib", "1.4"},
		{"ncurses", "6.6"},
		{"autoconf", "2.73"},
		{"automake", "1.20"},
		{"libtool", "2.5.4"},
		{"openssl", "4.1.1"},
		{"erofs-utils", "1.9.4"},
		{"rsync", "3.5.3"},
		{"glibc", "2.44"},
		{"skalibs", "2.16.0.0"},
		{"execline", "2.10.0.0"},
		{"s6", "2.15.1.1"},
		{"s6-linux-init", "1.2.0.2"},
		{"s6-rc", "0.8.0.0"},
	}
	idx := index.Index{SchemaVersion: index.SchemaVersion}
	for _, pkg := range pkgs {
		idx.Packages = append(idx.Packages, index.IndexPackage{
			Name: pkg.name,
			Versions: []index.IndexVersion{{
				Version: pkg.version,
				URL:     "https://example.invalid/" + pkg.name + "-" + pkg.version + ".tar.gz",
			}},
		})
	}
	indexDir := t.TempDir()
	if err := idx.Save(indexDir); err != nil {
		t.Fatalf("save index: %v", err)
	}

	sm, err := source.NewSourceManager(t.TempDir(), prebuilts, source.WithIndex(filepath.Join(indexDir, index.FileName)))
	if err != nil {
		t.Fatalf("NewSourceManager: %v", err)
	}

	bundle, err := FromSource(prebuilts, sm)
	if err != nil {
		t.Fatalf("FromSource: %v", err)
	}

	kernel := bundle.TargetPkgs.Kernel
	if kernel.Arch != ZeroWArch || kernel.Defconfig != ZeroWDefconfig || !kernel.LLVM {
		t.Errorf("unexpected kernel config: arch=%q defconfig=%q llvm=%v",
			kernel.Arch, kernel.Defconfig, kernel.LLVM)
	}
	if got := kernel.ConfigOptions; len(got) != len(ZeroWConfigOptions()) {
		t.Errorf("ConfigOptions = %v, want %v", got, ZeroWConfigOptions())
	}

	images := bundle.Images()
	if len(images) != 2 || images[0].Name() != "rpi-zero-w-boot" || images[1].Name() != "rpi-zero-w-rootfs" {
		t.Errorf("Images() = %v, want rpi-zero-w-boot and rpi-zero-w-rootfs", images)
	}

	hostNames := make(map[string]bool)
	for pkg := range bundle.HostPkgs.AllPkgs() {
		hostNames[pkg.Name()] = true
	}
	for _, want := range []string{"clang", "cmake", "python", "erofs-utils"} {
		if !hostNames[want] {
			t.Errorf("HostPkgs missing %q", want)
		}
	}

	targetNames := make(map[string]bool)
	for pkg := range bundle.TargetPkgs.AllPkgs() {
		targetNames[pkg.Name()] = true
	}
	for _, want := range []string{
		"raspi-firmware-src",
		"linux",
		"linux-image",
		"linux-dtbs",
		"linux-modules",
		"rpi-zero-w-initramfs",
		"rpi-zero-w-boot-files",
		"linux-headers",
		"glibc",
		"libgcc",
		"libstdcxx",
		"s6init",
	} {
		if !targetNames[want] {
			t.Errorf("TargetPkgs missing %q", want)
		}
	}

	if targetNames["clang"] {
		t.Errorf("TargetPkgs must not contain host toolchain clang")
	}
	if hostNames["linux"] {
		t.Errorf("HostPkgs must not contain target package linux")
	}
}
