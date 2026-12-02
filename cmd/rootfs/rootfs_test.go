package main

import (
	"io/fs"
	"strings"
	"testing"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/bundles/base"
	"github.com/Tnze/TnzeOS/bundles/common"
	"github.com/Tnze/TnzeOS/bundles/rootfs"
)

func TestNewRootfs(t *testing.T) {
	pkg, err := newRootfs(common.Prebuilt(), rootfsOptions{
		Triplet:      "aarch64-linux-gnu",
		KernelArch:   "arm64",
		BuildTriplet: "x86_64-pc-linux-gnu",
		LibC:         base.GLibC,
		Init:         "s6",
	})
	if err != nil {
		t.Fatalf("newRootfs: %v", err)
	}
	if pkg == nil {
		t.Fatal("newRootfs returned nil")
	}

	desc := pkg.Descriptor()
	if desc.Name != "rootfs" {
		t.Fatalf("descriptor name = %q, want rootfs", desc.Name)
	}

	names := make(map[string]bool)
	for _, dep := range desc.InputDeps {
		names[dep.Descriptor().Name] = true
	}
	for _, want := range []string{
		"glibc", "bash", "coreutils", "skalibs", "execline",
		"s6", "s6-linux-init", "util-linux-rootfs", "rootfs-base",
	} {
		if !names[want] {
			t.Errorf("rootfs members do not contain %q: %v", want, names)
		}
	}

	basePkg := findBasePkg(t, desc)
	if got := baseFile(t, basePkg, "etc/os-release"); !strings.Contains(got.Data, "aarch64-linux-gnu") ||
		!strings.Contains(got.Data, "glibc") {
		t.Errorf("os-release = %q", got.Data)
	}
	if got := baseFile(t, basePkg, "usr/sbin/init"); got.Mode.Perm() != 0o755 {
		t.Errorf("/usr/sbin/init mode = %v, want 0755", got.Mode)
	}
}

func TestNewRootfsMusl(t *testing.T) {
	pkg, err := newRootfs(common.Prebuilt(), rootfsOptions{
		Triplet:      "aarch64-linux-musl",
		KernelArch:   "arm64",
		BuildTriplet: "x86_64-pc-linux-gnu",
		LibC:         base.Musl,
		Init:         "s6",
	})
	if err != nil {
		t.Fatalf("newRootfs: %v", err)
	}
	basePkg := findBasePkg(t, pkg.Descriptor())
	if got := baseFile(t, basePkg, "etc/os-release"); !strings.Contains(got.Data, "musl") {
		t.Errorf("os-release = %q", got.Data)
	}
}

func TestRootfsBaseOverride(t *testing.T) {
	custom := &rootfs.Base{Files: []rootfs.File{
		{Path: "etc", Mode: fs.ModeDir | 0o755},
		{Path: "etc/custom", Mode: 0o644, Data: "custom\n"},
	}}
	pkg, err := newRootfs(common.Prebuilt(), rootfsOptions{
		Triplet:      "aarch64-linux-gnu",
		KernelArch:   "arm64",
		BuildTriplet: "x86_64-pc-linux-gnu",
		LibC:         base.GLibC,
		Init:         "s6",
		Base:         custom,
	})
	if err != nil {
		t.Fatalf("newRootfs: %v", err)
	}
	basePkg := findBasePkg(t, pkg.Descriptor())
	if basePkg.Files != custom {
		t.Fatal("rootfs did not use the overridden base tree")
	}
}

func TestHostBuildCC(t *testing.T) {
	pkg, err := newRootfs(common.Prebuilt(), rootfsOptions{
		Triplet:      "aarch64-linux-gnu",
		KernelArch:   "arm64",
		BuildTriplet: "x86_64-pc-linux-gnu",
		LibC:         base.GLibC,
		Init:         "s6",
	})
	if err != nil {
		t.Fatalf("newRootfs: %v", err)
	}
	for _, dep := range pkg.Descriptor().InputDeps {
		switch dep.Descriptor().Name {
		case "bash", "coreutils", "util-linux-rootfs":
			if !hasPrebuiltGCC(dep) {
				t.Errorf("%s does not depend on the prebuilt host gcc", dep.Descriptor().Name)
			}
		}
	}
}

func hasPrebuiltGCC(pkg build.Pkg) bool {
	for _, dep := range pkg.Descriptor().BuildDeps {
		desc := dep.Descriptor()
		if desc.Name == "gcc" && desc.Category == build.CategoryPrebuilt {
			return true
		}
	}
	return false
}

func TestRootfsDefaults(t *testing.T) {
	var opts rootfsOptions
	opts.setDefaults()

	if opts.Triplet != defaultTriplet {
		t.Errorf("Triplet = %q, want %q", opts.Triplet, defaultTriplet)
	}
	if opts.KernelArch != defaultArch {
		t.Errorf("KernelArch = %q, want %q", opts.KernelArch, defaultArch)
	}
	if opts.BuildTriplet != defaultBuild {
		t.Errorf("BuildTriplet = %q, want %q", opts.BuildTriplet, defaultBuild)
	}
	if opts.LibC != base.GLibC {
		t.Errorf("LibC = %q, want %q", opts.LibC, base.GLibC)
	}
	if opts.Init != "s6" {
		t.Errorf("Init = %q, want s6", opts.Init)
	}
}

func TestNewRootfsRejectsUnknownInit(t *testing.T) {
	_, err := newRootfs(common.Prebuilt(), rootfsOptions{Init: "systemd"})
	if err == nil {
		t.Fatal("newRootfs accepted an unsupported init system")
	}
}

func TestRootfsArchiveName(t *testing.T) {
	if got, want := rootfsArchiveName("aarch64-linux-gnu", "glibc", "s6"),
		"rootfs-aarch64-linux-gnu-glibc-s6"; got != want {
		t.Fatalf("archive name = %q, want %q", got, want)
	}
}

func findBasePkg(t *testing.T, desc *build.PkgDesc) *rootfs.Pkg {
	t.Helper()
	for _, dep := range desc.InputDeps {
		if dep.Descriptor().Name != "rootfs-base" {
			continue
		}
		pkg, ok := dep.(*rootfs.Pkg)
		if !ok {
			t.Fatalf("rootfs-base is %T", dep)
		}
		return pkg
	}
	t.Fatal("rootfs does not contain rootfs-base")
	return nil
}

func baseFile(t *testing.T, pkg *rootfs.Pkg, path string) rootfs.File {
	t.Helper()
	if pkg.Files == nil {
		t.Fatal("rootfs-base has no files")
	}
	for _, f := range pkg.Files.Files {
		if f.Path == path {
			return f
		}
	}
	t.Fatalf("rootfs-base does not contain %q", path)
	return rootfs.File{}
}
