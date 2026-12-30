package rpi

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Tnze/TnzeOS/build/source"
	"github.com/Tnze/TnzeOS/bundles/bootstrap"
	"github.com/Tnze/TnzeOS/index"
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
		{"erofs-utils", "1.9.4"},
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

	if bundle.Kernel.Arch != ZeroWArch || bundle.Kernel.Defconfig != ZeroWDefconfig || !bundle.Kernel.LLVM {
		t.Errorf("unexpected kernel config: arch=%q defconfig=%q llvm=%v",
			bundle.Kernel.Arch, bundle.Kernel.Defconfig, bundle.Kernel.LLVM)
	}
	if got := bundle.Kernel.ConfigOptions; len(got) != len(ZeroWConfigOptions()) {
		t.Errorf("ConfigOptions = %v, want %v", got, ZeroWConfigOptions())
	}

	images := bundle.Images()
	if len(images) != 1 || images[0].Name() != "rpi-zero-w-boot" {
		t.Errorf("Images() = %v, want rpi-zero-w-boot", images)
	}

	names := make(map[string]bool)
	for pkg := range bundle.AllPkgs() {
		names[pkg.Name()] = true
	}
	for _, want := range []string{
		"raspi-firmware-src",
		"linux",
		"linux-image",
		"linux-dtbs",
		"rpi-zero-w-initramfs",
		"rpi-zero-w-boot-files",
		"rpi-zero-w-boot",
	} {
		if !names[want] {
			t.Errorf("AllPkgs() missing %q", want)
		}
	}
}
