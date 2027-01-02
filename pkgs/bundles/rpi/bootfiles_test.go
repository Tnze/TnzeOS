package rpi

import (
	"io/fs"
	"slices"
	"testing"

	"github.com/Tnze/TnzeOS/build"
)

type testPkg struct {
	name string
}

func (p *testPkg) Name() string                { return p.name }
func (p *testPkg) Version() string             { return "1" }
func (p *testPkg) Category() build.PkgCategory { return build.CategoryDefault }
func (p *testPkg) Evaluate(build.BuildContext) error {
	return nil
}

type testContext struct {
	installs   []build.Pkg
	inputPkgs  []build.Pkg
	inputCount map[build.Pkg]int
	strings    map[string]string
	runs       [][]string
}

func newTestContext() *testContext {
	return &testContext{
		inputCount: make(map[build.Pkg]int),
		strings:    make(map[string]string),
	}
}

func (c *testContext) InstallBuild(pkg build.Pkg) { c.installs = append(c.installs, pkg) }
func (c *testContext) InstallSysroot(build.Pkg)   {}
func (c *testContext) InputPkg(pkg build.Pkg, target string) (string, error) {
	c.inputPkgs = append(c.inputPkgs, pkg)
	c.inputCount[pkg]++
	return c.WorkDir() + "/" + target, nil
}
func (c *testContext) InputString(content, target string) (string, error) {
	c.strings[target] = content
	return c.WorkDir() + "/" + target, nil
}
func (c *testContext) InputBlob(data []byte, target string) (string, error) {
	return c.InputString(string(data), target)
}
func (c *testContext) InputFile(string, string) (string, error) {
	return "", nil
}
func (c *testContext) InputFS(fs.FS, string) (string, error) {
	return "", nil
}
func (c *testContext) WritableInputPkg(pkg build.Pkg, target string) (string, error) {
	return c.InputPkg(pkg, target)
}
func (c *testContext) WritableInputString(content, target string) (string, error) {
	return c.InputString(content, target)
}
func (c *testContext) WritableInputBlob(data []byte, target string) (string, error) {
	return c.InputBlob(data, target)
}
func (c *testContext) WritableInputFile(path, target string) (string, error) {
	return c.InputFile(path, target)
}
func (c *testContext) WritableInputFS(fsys fs.FS, target string) (string, error) {
	return c.InputFS(fsys, target)
}
func (c *testContext) SetEnv(string, string)  {}
func (c *testContext) Symlink(string, string) {}
func (c *testContext) Output() string         { return "/output" }
func (c *testContext) WorkDir() string        { return "/build" }
func (c *testContext) JobServer() string      { return "/tmp/jobserver" }
func (c *testContext) SetRootWritable() error { return nil }
func (c *testContext) Run(_ string, command ...string) error {
	c.runs = append(c.runs, slices.Clone(command))
	return nil
}
func (c *testContext) RunAt(desc, _ string, command ...string) error {
	return c.Run(desc, command...)
}

func TestBootFilesPkgEvaluate(t *testing.T) {
	firmware := &testPkg{name: "firmware"}
	kernel := &testPkg{name: "kernel"}
	dtbs := &testPkg{name: "dtbs"}
	initramfs := &testPkg{name: "initramfs"}
	coreutils := &testPkg{name: "coreutils"}

	pkg := &BootFilesPkg{
		Firmware:      firmware,
		FirmwareFiles: []string{"bootcode.bin", "start4.elf", "fixup4.dat"},
		Files: []BootFile{
			{Pkg: kernel, Src: "boot/zImage", Dst: "kernel7.img"},
			{Pkg: kernel, Src: "boot/zImage", Dst: "kernel7l.img"},
			{Pkg: dtbs, Src: "dtbs/bcm2711-rpi-4-b.dtb", Dst: "bcm2711-rpi-4-b.dtb"},
		},
		Initramfs:     initramfs,
		InitramfsFile: "initramfs.cpio.gz",
		CoreUtils:     coreutils,
		ConfigTxt:     "enable_uart=1\n",
		Cmdline:       "root=/dev/mmcblk0p2\n",
		PkgName:       "test-boot-files",
	}

	ctx := newTestContext()
	if err := pkg.Evaluate(ctx); err != nil {
		t.Fatalf("Evaluate: %v", err)
	}
	if len(ctx.installs) != 1 || ctx.installs[0] != coreutils {
		t.Errorf("InstallBuild calls = %v, want only coreutils", ctx.installs)
	}
	for p, want := range map[build.Pkg]int{
		firmware:  1,
		kernel:    1,
		dtbs:      1,
		initramfs: 1,
	} {
		if got := ctx.inputCount[p]; got != want {
			t.Errorf("package %q mounted %d times, want %d", p.Name(), got, want)
		}
	}
	if got := ctx.strings["config.txt"]; got != pkg.ConfigTxt {
		t.Errorf("config.txt input = %q", got)
	}
	if got := ctx.strings["cmdline.txt"]; got != pkg.Cmdline {
		t.Errorf("cmdline.txt input = %q", got)
	}

	wantRuns := [][]string{
		{"cp", "/build/firmware/boot/bootcode.bin", "/output/bootcode.bin"},
		{"cp", "/build/firmware/boot/start4.elf", "/output/start4.elf"},
		{"cp", "/build/firmware/boot/fixup4.dat", "/output/fixup4.dat"},
		{"cp", "/build/file-input-2/boot/zImage", "/output/kernel7.img"},
		{"cp", "/build/file-input-2/boot/zImage", "/output/kernel7l.img"},
		{"cp", "/build/file-input-3/dtbs/bcm2711-rpi-4-b.dtb", "/output/bcm2711-rpi-4-b.dtb"},
		{"cp", "/build/initramfs/initramfs.cpio.gz", "/output/initramfs.cpio.gz"},
		{"cp", "/build/config.txt", "/output/config.txt"},
		{"cp", "/build/cmdline.txt", "/output/cmdline.txt"},
	}
	if len(ctx.runs) != len(wantRuns) {
		t.Fatalf("runs = %v, want %d runs", ctx.runs, len(wantRuns))
	}
	for i, want := range wantRuns {
		if !slices.Equal(ctx.runs[i], want) {
			t.Errorf("run %d = %v, want %v", i, ctx.runs[i], want)
		}
	}
}
