package base

import (
	"testing"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/bundles/common"
	"github.com/Tnze/TnzeOS/pkgs/source"
)

func TestNewMusl(t *testing.T) {
	b, err := New(common.Prebuilt(), Options{
		Kind:       Musl,
		Target:     "x86_64-linux-musl",
		KernelArch: "x86",
		Build:      "x86_64-pc-linux-gnu",
		Sources: Sources{
			Binutils: sourcePkg("binutils", "2.47", "dl/binutils-2.47.tar.lz"),
			GCC:      sourcePkg("gcc", "16.2.0", "dl/gcc-16.2.0.tar.xz"),
			LibC:     sourcePkg("musl", "1.2.6", "dl/musl-1.2.6.tar.gz"),
			Linux:    sourcePkg("linux", "7.3.1", "dl/linux-7.3.1.tar.xz"),
			Rsync:    sourcePkg("rsync", "3.5.2", "dl/rsync-3.5.2.tar.gz"),
		},
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if b.Target != "x86_64-linux-musl" {
		t.Fatalf("target = %q", b.Target)
	}
	if b.Toolchain == nil || b.Toolchain.GCC == nil || b.Toolchain.LibC == nil {
		t.Fatal("base does not expose the cross toolchain")
	}
	if pkg, ok := b.Provide("base"); !ok || pkg != b.Host {
		t.Fatalf("base does not resolve to the host bundle")
	}
	if pkg, ok := b.Provide("sysroot"); !ok || pkg != b.Sysroot {
		t.Fatalf("sysroot does not resolve to the sysroot bundle")
	}

	// Fill resolves both bundles and sets Target.
	target := &struct {
		Base    build.Pkg `dep-type:"build" dep-name:"base"`
		Sysroot build.Pkg `dep-type:"sysroot" dep-name:"sysroot"`
		Target  string
	}{}
	if err := b.Fill(target); err != nil {
		t.Fatalf("Fill: %v", err)
	}
	if target.Base != b.Host || target.Sysroot != b.Sysroot {
		t.Fatalf("Fill did not resolve base/sysroot")
	}
	if target.Target != b.Target {
		t.Fatalf("Target = %q, want %q", target.Target, b.Target)
	}
}

func sourcePkg(name, version, path string) *source.SourcePkg {
	return &source.SourcePkg{Name: name, Version: version, Path: path}
}
