package linux

import (
	"io/fs"
	"slices"
	"strings"
	"testing"

	"github.com/Tnze/TnzeOS/build"
)

type fakePkg struct {
	name, version string
}

func (p *fakePkg) Name() string                { return p.name }
func (p *fakePkg) Version() string             { return p.version }
func (p *fakePkg) Category() build.PkgCategory { return build.CategoryDefault }
func (p *fakePkg) Evaluate(build.BuildContext) error {
	return nil
}

type recordedRun struct {
	desc string
	argv []string
}

type recordedPkgInput struct {
	pkg      build.Pkg
	target   string
	writable bool
}

type fakeContext struct {
	runs         []recordedRun
	installs     []build.Pkg
	inputPkgs    []recordedPkgInput
	inputs       map[string]string
	inputFiles   map[string]string
	envs         map[string]string
	output       string
	workDir      string
	jobServer    string
	symlinks     [][2]string
	rootWritable bool
}

func newFakeContext() *fakeContext {
	return &fakeContext{
		inputs:     make(map[string]string),
		inputFiles: make(map[string]string),
		envs:       make(map[string]string),
		output:     "/output",
		workDir:    "/build",
		jobServer:  "/tmp/jobserver",
	}
}

func (c *fakeContext) InstallBuild(pkg build.Pkg) { c.installs = append(c.installs, pkg) }
func (c *fakeContext) InstallSysroot(pkg build.Pkg) {
	// KernelPkg does not install target packages.
}

func (c *fakeContext) InputPkg(pkg build.Pkg, target string) (string, error) {
	c.inputPkgs = append(c.inputPkgs, recordedPkgInput{pkg: pkg, target: target})
	return c.WorkDir() + "/" + target, nil
}

func (c *fakeContext) InputString(content, target string) (string, error) {
	c.inputs[target] = content
	return c.WorkDir() + "/" + target, nil
}

func (c *fakeContext) InputBlob(data []byte, target string) (string, error) {
	c.inputs[target] = string(data)
	return c.WorkDir() + "/" + target, nil
}

func (c *fakeContext) InputFile(path, target string) (string, error) {
	c.inputFiles[target] = path
	return c.WorkDir() + "/" + target, nil
}

func (c *fakeContext) InputFS(fsys fs.FS, target string) (string, error) {
	return c.WorkDir() + "/" + target, nil
}

func (c *fakeContext) WritableInputPkg(pkg build.Pkg, target string) (string, error) {
	c.inputPkgs = append(c.inputPkgs, recordedPkgInput{pkg: pkg, target: target, writable: true})
	return c.WorkDir() + "/" + target, nil
}

func (c *fakeContext) WritableInputString(content, target string) (string, error) {
	return c.InputString(content, target)
}

func (c *fakeContext) WritableInputBlob(data []byte, target string) (string, error) {
	return c.InputBlob(data, target)
}

func (c *fakeContext) WritableInputFile(path, target string) (string, error) {
	return c.InputFile(path, target)
}

func (c *fakeContext) WritableInputFS(fsys fs.FS, target string) (string, error) {
	return c.InputFS(fsys, target)
}

func (c *fakeContext) SetEnv(name, value string) { c.envs[name] = value }
func (c *fakeContext) Symlink(target, linkName string) {
	c.symlinks = append(c.symlinks, [2]string{target, linkName})
}
func (c *fakeContext) Output() string    { return c.output }
func (c *fakeContext) WorkDir() string   { return c.workDir }
func (c *fakeContext) JobServer() string { return c.jobServer }
func (c *fakeContext) SetRootWritable() error {
	c.rootWritable = true
	return nil
}

func (c *fakeContext) Run(desc string, command ...string) error {
	c.runs = append(c.runs, recordedRun{desc: desc, argv: slices.Clone(command)})
	return nil
}

func (c *fakeContext) RunAt(desc, workingDir string, command ...string) error {
	return c.Run(desc, command...)
}

func (c *fakeContext) run(desc string) *recordedRun {
	for i := range c.runs {
		if c.runs[i].desc == desc {
			return &c.runs[i]
		}
	}
	return nil
}

func newTestKernel() *KernelPkg {
	return &KernelPkg{
		Source: &fakePkg{name: "linux", version: "7.3.11"},
		Base:   &fakePkg{name: "base", version: "1"},
		Flex:   &fakePkg{name: "flex", version: "1"},
		BC:     &fakePkg{name: "bc", version: "1"},
		Arch:   "x86",
	}
}

func TestNormalizeDefconfig(t *testing.T) {
	tests := []struct {
		in, want string
	}{
		{"", "defconfig"},
		{"defconfig", "defconfig"},
		{"tinyconfig", "tinyconfig"},
		{"x86_64_defconfig", "x86_64_defconfig"},
		{"x86_64", "x86_64_defconfig"},
		{"  arm64  ", "arm64_defconfig"},
	}
	for _, tt := range tests {
		if got := normalizeDefconfig(tt.in); got != tt.want {
			t.Errorf("normalizeDefconfig(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestDefaultImage(t *testing.T) {
	tests := []struct {
		arch       string
		wantTarget string
		wantPath   string
		wantErr    bool
	}{
		{"x86", "bzImage", "arch/x86/boot/bzImage", false},
		{"arm64", "Image", "arch/arm64/boot/Image", false},
		{"riscv", "Image", "arch/riscv/boot/Image", false},
		{"arm", "zImage", "arch/arm/boot/zImage", false},
		{"sparc", "", "", true},
	}
	for _, tt := range tests {
		t.Run(tt.arch, func(t *testing.T) {
			target, path, err := defaultImage(tt.arch)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("defaultImage(%q) = %q, %q; want error", tt.arch, target, path)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if target != tt.wantTarget || path != tt.wantPath {
				t.Errorf("defaultImage(%q) = %q, %q; want %q, %q", tt.arch, target, path, tt.wantTarget, tt.wantPath)
			}
		})
	}
}

func TestKernelDefconfigAndOptions(t *testing.T) {
	k := newTestKernel()
	k.Defconfig = "x86_64"
	k.ConfigOptions = []string{"CONFIG_SERIAL_8250_CONSOLE=y", "# CONFIG_MODULES is not set"}

	ctx := newFakeContext()
	if err := k.Evaluate(ctx); err != nil {
		t.Fatal(err)
	}

	configure := ctx.run("configure")
	if configure == nil {
		t.Fatal("configure step not recorded")
	}
	wantConfigure := []string{"make", "-C", "/build/source", "O=/build/linux", "ARCH=x86", "x86_64_defconfig"}
	if !slices.Equal(configure.argv, wantConfigure) {
		t.Errorf("configure argv = %q, want %q", configure.argv, wantConfigure)
	}

	if got, want := ctx.inputs["kernel.config.options"], "CONFIG_SERIAL_8250_CONSOLE=y\n# CONFIG_MODULES is not set\n"; got != want {
		t.Errorf("config options input = %q, want %q", got, want)
	}
	options := ctx.run("configure-options")
	if options == nil {
		t.Fatal("configure-options step not recorded")
	}
	wantOptions := []string{
		"sh", "/build/source/scripts/kconfig/merge_config.sh", "-m", "-O", "/build/linux",
		"/build/linux/.config", "/build/kernel.config.options",
	}
	if !slices.Equal(options.argv, wantOptions) {
		t.Errorf("configure-options argv = %q, want %q", options.argv, wantOptions)
	}

	olddefconfig := ctx.run("olddefconfig")
	if olddefconfig == nil {
		t.Fatal("olddefconfig step not recorded")
	}
	wantOlddefconfig := []string{"make", "-C", "/build/source", "O=/build/linux", "ARCH=x86", "olddefconfig"}
	if !slices.Equal(olddefconfig.argv, wantOlddefconfig) {
		t.Errorf("olddefconfig argv = %q, want %q", olddefconfig.argv, wantOlddefconfig)
	}

	makeRun := ctx.run("make")
	if makeRun == nil {
		t.Fatal("make step not recorded")
	}
	wantMake := []string{"make", "-C", "/build/source", "O=/build/linux", "ARCH=x86", "vmlinux"}
	if !slices.Equal(makeRun.argv, wantMake) {
		t.Errorf("make argv = %q, want %q", makeRun.argv, wantMake)
	}

	installTree := ctx.run("install-build-tree")
	if installTree == nil || !slices.Equal(installTree.argv, []string{
		"cp", "-a", "/build/linux/.", "/output",
	}) {
		t.Fatalf("install-build-tree argv = %+v", installTree)
	}
	if ctx.run("make-modules") != nil {
		t.Error("modules should be built by KernelModulesPkg")
	}
}

func TestKernelConfigFile(t *testing.T) {
	k := newTestKernel()
	k.Arch = "arm64"
	k.ConfigFile = "configs/arm64.config"

	ctx := newFakeContext()
	if err := k.Evaluate(ctx); err != nil {
		t.Fatal(err)
	}

	if got := ctx.inputFiles["kernel.config"]; got != "configs/arm64.config" {
		t.Errorf("config input file = %q, want configs/arm64.config", got)
	}
	configure := ctx.run("configure")
	if configure == nil || !slices.Equal(configure.argv, []string{
		"install", "-D", "-m", "0644", "/build/kernel.config", "/build/linux/.config",
	}) {
		t.Fatalf("configure argv = %+v", configure)
	}
	olddefconfig := ctx.run("olddefconfig")
	if olddefconfig == nil || !slices.Equal(olddefconfig.argv, []string{
		"make", "-C", "/build/source", "O=/build/linux", "ARCH=arm64", "olddefconfig",
	}) {
		t.Fatalf("olddefconfig argv = %+v", olddefconfig)
	}
	makeRun := ctx.run("make")
	if makeRun == nil || !slices.Equal(makeRun.argv, []string{
		"make", "-C", "/build/source", "O=/build/linux", "ARCH=arm64", "vmlinux",
	}) {
		t.Fatalf("make argv = %+v", makeRun)
	}
	if ctx.run("install-build-tree") == nil {
		t.Fatal("install-build-tree step not recorded")
	}
}

func TestKernelConfigFileAndDefconfigConflict(t *testing.T) {
	k := newTestKernel()
	k.Defconfig = "defconfig"
	k.ConfigFile = "kernel.config"
	if err := k.Evaluate(newFakeContext()); err == nil {
		t.Error("expected error when both Defconfig and ConfigFile are set")
	}
}

func TestKernelInvalidConfigOption(t *testing.T) {
	k := newTestKernel()
	k.ConfigOptions = []string{"CONFIG_FOO"}
	if err := k.Evaluate(newFakeContext()); err == nil {
		t.Error("expected error for invalid config option")
	}
}

func TestKernelDefaultBuild(t *testing.T) {
	k := newTestKernel()

	ctx := newFakeContext()
	if err := k.Evaluate(ctx); err != nil {
		t.Fatal(err)
	}

	configure := ctx.run("configure")
	if configure == nil || configure.argv[len(configure.argv)-1] != "defconfig" {
		t.Fatalf("configure argv = %+v", configure)
	}
	makeRun := ctx.run("make")
	if makeRun == nil || makeRun.argv[len(makeRun.argv)-1] != "vmlinux" {
		t.Fatalf("make argv = %+v", makeRun)
	}
	symvers := ctx.run("install-symvers")
	wantSymvers := []string{"cp", "/build/linux/vmlinux.symvers", "/build/linux/Module.symvers"}
	if symvers == nil || !slices.Equal(symvers.argv, wantSymvers) {
		t.Fatalf("install-symvers argv = %+v", symvers)
	}
	if ctx.run("make-modules") != nil {
		t.Fatal("KernelPkg should not build modules")
	}
}

func TestKernelImagePkg(t *testing.T) {
	k := newTestKernel()
	k.LLVM = true
	m := k.Image()

	if got, want := m.Name(), "linux-image"; got != want {
		t.Errorf("Name() = %q, want %q", got, want)
	}
	if got, want := m.Version(), k.Version(); got != want {
		t.Errorf("Version() = %q, want %q", got, want)
	}

	ctx := newFakeContext()
	if err := m.Evaluate(ctx); err != nil {
		t.Fatal(err)
	}

	if len(ctx.inputPkgs) != 2 {
		t.Fatalf("inputPkgs = %+v, want source and kernel inputs", ctx.inputPkgs)
	}
	if ctx.inputPkgs[0].pkg != k.Source || ctx.inputPkgs[0].target != "source" || ctx.inputPkgs[0].writable {
		t.Errorf("source input = %+v", ctx.inputPkgs[0])
	}
	if ctx.inputPkgs[1].pkg != k || ctx.inputPkgs[1].target != "linux" || !ctx.inputPkgs[1].writable {
		t.Errorf("kernel input = %+v", ctx.inputPkgs[1])
	}

	makeRun := ctx.run("make")
	wantMake := []string{
		"make", "-C", "/build/source", "O=/build/linux", "ARCH=x86",
		"LLVM=1", "LLVM_IAS=1", "bzImage",
	}
	if makeRun == nil || !slices.Equal(makeRun.argv, wantMake) {
		t.Fatalf("make argv = %+v", makeRun)
	}

	image := ctx.run("install-image")
	if image == nil || !slices.Equal(image.argv, []string{
		"cp", "/build/linux/arch/x86/boot/bzImage", "/output/boot/bzImage",
	}) {
		t.Fatalf("install-image argv = %+v", image)
	}
	systemMap := ctx.run("install-System.map")
	if systemMap == nil || !slices.Equal(systemMap.argv, []string{
		"cp", "/build/linux/System.map", "/output/boot/System.map",
	}) {
		t.Fatalf("install-System.map argv = %+v", systemMap)
	}
	config := ctx.run("install-config")
	if config == nil || !slices.Equal(config.argv, []string{
		"cp", "/build/linux/.config", "/output/boot/config",
	}) {
		t.Fatalf("install-config argv = %+v", config)
	}
}

func TestKernelDTBsPkg(t *testing.T) {
	k := newTestKernel()
	k.LLVM = true
	m := k.DTBs()

	if got, want := m.Name(), "linux-dtbs"; got != want {
		t.Errorf("Name() = %q, want %q", got, want)
	}
	if got, want := m.Version(), k.Version(); got != want {
		t.Errorf("Version() = %q, want %q", got, want)
	}

	ctx := newFakeContext()
	if err := m.Evaluate(ctx); err != nil {
		t.Fatal(err)
	}

	if len(ctx.inputPkgs) != 2 {
		t.Fatalf("inputPkgs = %+v, want source and kernel inputs", ctx.inputPkgs)
	}
	if ctx.inputPkgs[0].pkg != k.Source || ctx.inputPkgs[0].target != "source" || ctx.inputPkgs[0].writable {
		t.Errorf("source input = %+v", ctx.inputPkgs[0])
	}
	if ctx.inputPkgs[1].pkg != k || ctx.inputPkgs[1].target != "linux" || !ctx.inputPkgs[1].writable {
		t.Errorf("kernel input = %+v", ctx.inputPkgs[1])
	}

	dtbs := ctx.run("make-dtbs")
	wantDTBs := []string{
		"make", "-C", "/build/source", "O=/build/linux", "ARCH=x86",
		"LLVM=1", "LLVM_IAS=1", "dtbs",
	}
	if dtbs == nil || !slices.Equal(dtbs.argv, wantDTBs) {
		t.Fatalf("make-dtbs argv = %+v", dtbs)
	}
	install := ctx.run("install-dtbs")
	wantInstall := []string{
		"make", "-C", "/build/source", "O=/build/linux", "ARCH=x86",
		"LLVM=1", "LLVM_IAS=1", "INSTALL_DTBS_PATH=/output/dtbs", "dtbs_install",
	}
	if install == nil || !slices.Equal(install.argv, wantInstall) {
		t.Fatalf("install-dtbs argv = %+v", install)
	}
}

func TestKernelModulesPkg(t *testing.T) {
	k := newTestKernel()
	k.LLVM = true
	m := k.Modules()

	if got, want := m.Name(), "linux-modules"; got != want {
		t.Errorf("Name() = %q, want %q", got, want)
	}
	if got, want := m.Version(), k.Version(); got != want {
		t.Errorf("Version() = %q, want %q", got, want)
	}

	ctx := newFakeContext()
	if err := m.Evaluate(ctx); err != nil {
		t.Fatal(err)
	}

	if len(ctx.inputPkgs) != 2 {
		t.Fatalf("inputPkgs = %+v, want source and kernel inputs", ctx.inputPkgs)
	}
	if ctx.inputPkgs[0].pkg != k.Source || ctx.inputPkgs[0].target != "source" || ctx.inputPkgs[0].writable {
		t.Errorf("source input = %+v", ctx.inputPkgs[0])
	}
	if ctx.inputPkgs[1].pkg != k || ctx.inputPkgs[1].target != "linux" || !ctx.inputPkgs[1].writable {
		t.Errorf("kernel input = %+v", ctx.inputPkgs[1])
	}

	modules := ctx.run("make-modules")
	wantModules := []string{
		"make", "-C", "/build/source", "O=/build/linux", "ARCH=x86",
		"LLVM=1", "LLVM_IAS=1", "modules",
	}
	if modules == nil || !slices.Equal(modules.argv, wantModules) {
		t.Fatalf("make-modules argv = %+v", modules)
	}
	install := ctx.run("make-install")
	wantInstall := []string{
		"make", "-C", "/build/source", "O=/build/linux", "ARCH=x86",
		"LLVM=1", "LLVM_IAS=1", "INSTALL_MOD_PATH=/output/usr", "modules_install",
	}
	if install == nil || !slices.Equal(install.argv, wantInstall) {
		t.Fatalf("make-install argv = %+v", install)
	}
	clean := ctx.run("clean-module-links")
	wantClean := []string{
		"find", "/output/usr/lib/modules", "-type", "l", "(", "-name", "build", "-o", "-name", "source", ")", "-delete",
	}
	if clean == nil || !slices.Equal(clean.argv, wantClean) {
		t.Fatalf("clean-module-links argv = %+v", clean)
	}
}

func TestKernelOutOfTreeModulesPkg(t *testing.T) {
	k := newTestKernel()
	k.LLVM = true
	src := &fakePkg{name: "hello", version: "1.0"}
	m := k.OutOfTreeModules(src)
	m.InstallModDir = "extra"

	if got, want := m.Name(), "hello-modules"; got != want {
		t.Errorf("Name() = %q, want %q", got, want)
	}
	if got, want := m.Version(), "1.0"; got != want {
		t.Errorf("Version() = %q, want %q", got, want)
	}

	ctx := newFakeContext()
	if err := m.Evaluate(ctx); err != nil {
		t.Fatal(err)
	}

	if len(ctx.inputPkgs) != 3 {
		t.Fatalf("inputPkgs = %+v, want source, kernel and module inputs", ctx.inputPkgs)
	}
	if ctx.inputPkgs[0].pkg != k.Source || ctx.inputPkgs[0].target != "source" || ctx.inputPkgs[0].writable {
		t.Errorf("kernel source input = %+v", ctx.inputPkgs[0])
	}
	if ctx.inputPkgs[1].pkg != k || ctx.inputPkgs[1].target != "linux" || !ctx.inputPkgs[1].writable {
		t.Errorf("kernel input = %+v", ctx.inputPkgs[1])
	}
	if ctx.inputPkgs[2].pkg != src || ctx.inputPkgs[2].target != "module" || !ctx.inputPkgs[2].writable {
		t.Errorf("module input = %+v", ctx.inputPkgs[2])
	}

	modules := ctx.run("make-modules")
	wantModules := []string{
		"make", "-C", "/build/source", "O=/build/linux", "ARCH=x86",
		"LLVM=1", "LLVM_IAS=1", "M=/build/module", "modules",
	}
	if modules == nil || !slices.Equal(modules.argv, wantModules) {
		t.Fatalf("make-modules argv = %+v", modules)
	}
	install := ctx.run("make-install")
	wantInstall := []string{
		"make", "-C", "/build/source", "O=/build/linux", "ARCH=x86",
		"LLVM=1", "LLVM_IAS=1", "M=/build/module", "INSTALL_MOD_PATH=/output/usr",
		"INSTALL_MOD_DIR=extra", "modules_install",
	}
	if install == nil || !slices.Equal(install.argv, wantInstall) {
		t.Fatalf("make-install argv = %+v", install)
	}
}

func TestKernelLLVMArgs(t *testing.T) {
	k := newTestKernel()
	k.LLVM = true

	ctx := newFakeContext()
	if err := k.Evaluate(ctx); err != nil {
		t.Fatal(err)
	}
	for _, desc := range []string{"configure", "make"} {
		run := ctx.run(desc)
		if run == nil {
			t.Fatalf("%s step not recorded", desc)
		}
		if !slices.Contains(run.argv, "LLVM=1") || !slices.Contains(run.argv, "LLVM_IAS=1") {
			t.Errorf("%s argv = %q, want LLVM=1 and LLVM_IAS=1", desc, run.argv)
		}
	}
}

func TestKernelCrossCompileArgs(t *testing.T) {
	k := newTestKernel()
	k.Arch = "arm64"
	k.Target = "aarch64-linux-gnu"
	k.CrossCC = &fakePkg{name: "gcc", version: "1"}
	k.CrossBinUtils = &fakePkg{name: "binutils", version: "1"}

	ctx := newFakeContext()
	if err := k.Evaluate(ctx); err != nil {
		t.Fatal(err)
	}
	configure := ctx.run("configure")
	if configure == nil {
		t.Fatal("configure step not recorded")
	}
	joined := strings.Join(configure.argv, " ")
	if !strings.Contains(joined, "CROSS_COMPILE=aarch64-linux-gnu-") {
		t.Errorf("configure argv = %q, want CROSS_COMPILE", configure.argv)
	}
}
