package s6init

import (
	"io/fs"
	"iter"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/build/source"
	"github.com/Tnze/TnzeOS/index"
	"github.com/Tnze/TnzeOS/pkgs/build/skarnet"
)

func TestBundleIdentity(t *testing.T) {
	b := &S6InitBundle{}
	if b.Name() != "s6init" {
		t.Fatalf("Name() = %q, want s6init", b.Name())
	}
	if b.Version() != "1" {
		t.Fatalf("Version() = %q, want 1", b.Version())
	}
	if b.Category() != build.CategoryDefault {
		t.Fatalf("Category() = %v, want default", b.Category())
	}

	custom := &S6InitBundle{PkgName: "my-s6", PkgVersion: "2"}
	if custom.Name() != "my-s6" || custom.Version() != "2" {
		t.Fatalf("custom identity = %s-%s, want my-s6-2", custom.Name(), custom.Version())
	}
}

func TestServiceNamesAndValidation(t *testing.T) {
	b := &S6InitBundle{serviceNames: map[string]struct{}{}}
	if _, err := b.AddLongrun(""); err == nil {
		t.Fatal("AddLongrun with empty name succeeded")
	}
	for _, name := range []string{".hidden", "a/b", "s6-rc-foo", "s6rc-foo", "default"} {
		if _, err := b.AddLongrun(name); err == nil {
			t.Errorf("AddLongrun(%q) succeeded, want error", name)
		}
	}

	if _, err := b.AddLongrun("web"); err != nil {
		t.Fatalf("AddLongrun(web): %v", err)
	}
	if _, err := b.AddLongrun("web"); err == nil {
		t.Fatal("duplicate AddLongrun succeeded")
	}

	if _, err := b.AddOneshot("init-net"); err != nil {
		t.Fatalf("AddOneshot(init-net): %v", err)
	}
	if err := b.AddInitCommand(); err == nil {
		t.Fatal("empty AddInitCommand succeeded")
	}
	if err := b.AddInitCommand("echo"); err != nil {
		t.Fatalf("AddInitCommand: %v", err)
	}
	if err := b.AddShutdownCommand("/bin/true"); err != nil {
		t.Fatalf("AddShutdownCommand: %v", err)
	}
}

func TestValidateServices(t *testing.T) {
	b := &S6InitBundle{serviceNames: map[string]struct{}{}}
	web, _ := b.AddLongrun("web")
	web.DependOn("net")
	_, _ = b.AddOneshot("net")
	if err := b.validateServices(); err == nil {
		t.Fatal("validateServices succeeded for oneshot without up command")
	}

	net := b.services[1].(*OneshotService)
	web.Command("/usr/bin/web", "-f")
	net.Up("/sbin/ip", "link", "set", "lo", "up")
	if err := b.validateServices(); err != nil {
		t.Fatalf("validateServices: %v", err)
	}

	unknown := &S6InitBundle{serviceNames: map[string]struct{}{}}
	svc, _ := unknown.AddLongrun("svc")
	svc.Command("/bin/true").DependOn("missing")
	if err := unknown.validateServices(); err == nil {
		t.Fatal("validateServices succeeded with unknown dependency")
	}

	cyclic := &S6InitBundle{serviceNames: map[string]struct{}{}}
	a, _ := cyclic.AddLongrun("a")
	c, _ := cyclic.AddLongrun("b")
	a.Command("/bin/true").DependOn("b")
	c.Command("/bin/true").DependOn("a")
	if err := cyclic.validateServices(); err == nil {
		t.Fatal("validateServices succeeded with dependency cycle")
	}
}

func TestServiceSourceFS(t *testing.T) {
	b := &S6InitBundle{serviceNames: map[string]struct{}{}}
	web, _ := b.AddLongrun("web")
	web.DependOn("net", "net").
		Environment("PORT", "8080").
		Command("/usr/bin/web", "-f", "hello world").
		NotificationFD(3).
		TimeoutFinish(1500 * time.Millisecond)
	net, _ := b.AddOneshot("net")
	net.Up("/sbin/ip", "link", "set", "lo", "up").
		Down("/sbin/ip", "link", "set", "lo", "down")

	if err := b.validateServices(); err != nil {
		t.Fatalf("validateServices: %v", err)
	}
	m, err := b.serviceSourceFS()
	if err != nil {
		t.Fatalf("serviceSourceFS: %v", err)
	}

	read := func(name string) string {
		t.Helper()
		data, err := fs.ReadFile(m, name)
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		return string(data)
	}
	if got := read("web/type"); got != "longrun\n" {
		t.Errorf("web/type = %q", got)
	}
	if got := read("web/run"); got != "#!/usr/bin/execlineb -P\n\"s6-envdir\" \"./env\" \"/usr/bin/web\" \"-f\" \"hello world\"\n" {
		t.Errorf("web/run = %q", got)
	}
	if got := read("web/notification-fd"); got != "3\n" {
		t.Errorf("web/notification-fd = %q", got)
	}
	if got := read("web/timeout-finish"); got != "1500\n" {
		t.Errorf("web/timeout-finish = %q", got)
	}
	if got := read("web/env/PORT"); got != "8080\n" {
		t.Errorf("web/env/PORT = %q", got)
	}
	if got := read("web/dependencies.d/net"); got != "" {
		t.Errorf("web/dependencies.d/net = %q", got)
	}
	info, err := fs.Stat(m, "web/run")
	if err != nil {
		t.Fatalf("stat web/run: %v", err)
	}
	if info.Mode().Perm() != 0o755 {
		t.Errorf("web/run mode = %o, want 755", info.Mode().Perm())
	}

	if got := read("net/type"); got != "oneshot\n" {
		t.Errorf("net/type = %q", got)
	}
	if got := read("net/up"); got != "\"/sbin/ip\" \"link\" \"set\" \"lo\" \"up\"\n" {
		t.Errorf("net/up = %q", got)
	}
	if got := read("net/down"); got != "\"/sbin/ip\" \"link\" \"set\" \"lo\" \"down\"\n" {
		t.Errorf("net/down = %q", got)
	}
	if got := read("default/type"); got != "bundle\n" {
		t.Errorf("default/type = %q", got)
	}
	for _, name := range []string{"default/contents.d/net", "default/contents.d/web"} {
		if _, err := fs.Stat(m, name); err != nil {
			t.Errorf("missing %s: %v", name, err)
		}
	}
}

func TestGeneratedScripts(t *testing.T) {
	b := &S6InitBundle{serviceNames: map[string]struct{}{}}
	if err := b.AddInitCommand("/bin/echo", "hello world"); err != nil {
		t.Fatal(err)
	}
	if err := b.AddShutdownCommand("/bin/echo", "bye"); err != nil {
		t.Fatal(err)
	}
	skel := b.skelFS()
	for _, name := range []string{"rc.init", "rc.shutdown", "runlevel", "rc.shutdown.final"} {
		info, err := fs.Stat(skel, name)
		if err != nil {
			t.Fatalf("missing %s: %v", name, err)
		}
		if info.Mode().Perm() != 0o755 {
			t.Errorf("%s mode = %o, want 755", name, info.Mode().Perm())
		}
	}
	rcInit, _ := fs.ReadFile(skel, "rc.init")
	initText := string(rcInit)
	for _, want := range []string{
		"#!/usr/bin/execlineb -P\n",
		`foreground { "mount" "-t" "proc" "proc" "/proc" }`,
		`foreground { "mount" "-t" "sysfs" "sysfs" "/sys" }`,
		`foreground { "mount" "-t" "tmpfs" "-o" "mode=1777" "tmpfs" "/tmp" }`,
		`foreground { "s6-rc-init" "/run/service" }`,
		`foreground { "/bin/echo" "hello world" }`,
		`"s6-rc" "-u" "change" "default"`,
	} {
		if !strings.Contains(initText, want) {
			t.Errorf("rc.init missing %q:\n%s", want, initText)
		}
	}
	if strings.Index(initText, `"s6-rc-init"`) > strings.Index(initText, `"/bin/echo"`) {
		t.Error("rc.init runs custom commands before s6-rc-init")
	}
	if strings.Index(initText, `"/bin/echo"`) > strings.Index(initText, `"s6-rc" "-u"`) {
		t.Error("rc.init starts default bundle before custom commands")
	}
	rcShutdown, _ := fs.ReadFile(skel, "rc.shutdown")
	shutdownText := string(rcShutdown)
	if !strings.Contains(shutdownText, `foreground { "/bin/echo" "bye" }`) {
		t.Errorf("rc.shutdown missing custom command:\n%s", shutdownText)
	}
	if strings.Index(shutdownText, `"/bin/echo"`) > strings.Index(shutdownText, `"s6-rc" "-v2"`) {
		t.Error("rc.shutdown stops services before custom commands")
	}
}

type fakePkg struct {
	name string
}

func (p *fakePkg) Name() string                { return p.name }
func (p *fakePkg) Version() string             { return "1" }
func (p *fakePkg) Category() build.PkgCategory { return build.CategoryDefault }
func (p *fakePkg) Evaluate(build.BuildContext) error {
	return nil
}

type fakeBinUtils struct {
	fakePkg
}

func (p *fakeBinUtils) Target() string     { return "x86_64-pc-linux-gnu" }
func (p *fakeBinUtils) ToolPrefix() string { return "" }

type fakeToolchain struct {
	fakePkg
}

func (p *fakeToolchain) LookupToolchain(triple string) (build.Toolchain, bool) {
	return build.Toolchain{
		ToolchainBundle: p,
		Triple:          triple,
		CC:              "cc",
		AR:              "ar",
	}, true
}

type fakeProvider []build.Pkg

func (p fakeProvider) AllPkgs() iter.Seq[build.Pkg] {
	return func(yield func(build.Pkg) bool) {
		for _, pkg := range p {
			if !yield(pkg) {
				return
			}
		}
	}
}

func newFakeProvider() fakeProvider {
	var pkgs fakeProvider
	for _, name := range []string{
		"bash", "coreutils", "diffutils", "findutils", "util-linux",
		"gawk", "grep", "sed", "make", "glibc", "linux-headers", "tar",
	} {
		pkgs = append(pkgs, &fakePkg{name: name})
	}
	pkgs = append(pkgs, &fakeBinUtils{fakePkg{name: "binutils"}})
	pkgs = append(pkgs, &fakeToolchain{fakePkg{name: "toolchain"}})
	return pkgs
}

func TestNewS6Init(t *testing.T) {
	provider := newFakeProvider()

	idx := index.Index{SchemaVersion: index.SchemaVersion}
	for _, name := range []string{"skalibs", "execline", "s6", "s6-linux-init", "s6-rc"} {
		idx.Packages = append(idx.Packages, index.IndexPackage{
			Name: name,
			Versions: []index.IndexVersion{{
				Version: "1",
				URL:     "https://example.invalid/" + name + "-1.tar.gz",
			}},
		})
	}
	indexDir := t.TempDir()
	if err := idx.Save(indexDir); err != nil {
		t.Fatalf("save index: %v", err)
	}

	sm, err := source.NewSourceManager(t.TempDir(), provider, source.WithIndex(filepath.Join(indexDir, index.FileName)))
	if err != nil {
		t.Fatalf("NewSourceManager: %v", err)
	}

	b, err := NewS6Init(provider, provider, sm, "aarch64-linux-gnu")
	if err != nil {
		t.Fatalf("NewS6Init: %v", err)
	}
	if b.targetSkalibs.Name() != "skalibs" || b.targetS6LinuxInit.Name() != "s6-linux-init" || b.targetS6RC.Name() != "s6-rc" {
		t.Errorf("unexpected target packages: %v %v %v", b.targetSkalibs.Name(), b.targetS6LinuxInit.Name(), b.targetS6RC.Name())
	}
	if !b.targetS6RC.(*skarnet.S6RCPkg).ExcludeUpdate {
		t.Error("default target s6-rc does not exclude s6-rc-update")
	}
	if b.targetS6RCWithUpdate.(*skarnet.S6RCPkg).ExcludeUpdate {
		t.Error("s6-rc with update excludes s6-rc-update")
	}
}

func TestEvaluatePlan(t *testing.T) {
	b := &S6InitBundle{
		hostSkalibs:          &fakePkg{"host-skalibs"},
		hostExecline:         &fakePkg{"host-execline"},
		hostS6:               &fakePkg{"host-s6"},
		hostS6LinuxInit:      &fakePkg{"host-s6-linux-init"},
		hostS6RC:             &fakePkg{"host-s6-rc"},
		coreUtils:            &fakePkg{"coreutils"},
		targetSkalibs:        &fakePkg{"skalibs"},
		targetExecline:       &fakePkg{"execline"},
		targetS6:             &fakePkg{"s6"},
		targetS6LinuxInit:    &fakePkg{"s6-linux-init"},
		targetS6RC:           &fakePkg{"s6-rc"},
		targetS6RCWithUpdate: &fakePkg{"s6-rc-with-update"},
		serviceNames:         map[string]struct{}{},
	}
	svc, err := b.AddLongrun("web")
	if err != nil {
		t.Fatal(err)
	}
	svc.Command("/usr/bin/web", "-f")
	if err := b.AddInitCommand("/bin/echo", "init"); err != nil {
		t.Fatal(err)
	}

	ctx := newFakeContext()
	if err := b.Evaluate(ctx); err != nil {
		t.Fatalf("Evaluate: %v", err)
	}

	if got := len(ctx.installBuild); got != 6 {
		t.Errorf("InstallBuild calls = %d, want 6", got)
	}
	if got := len(ctx.installSysroot); got != 5 {
		t.Errorf("InstallSysroot calls = %d, want 5", got)
	}
	if !slices.ContainsFunc(ctx.installSysroot, func(p build.Pkg) bool { return p.Name() == "s6-rc" }) {
		t.Error("Evaluate did not install target s6-rc")
	}
	if slices.ContainsFunc(ctx.installSysroot, func(p build.Pkg) bool { return p.Name() == "s6-rc-with-update" }) {
		t.Error("Evaluate installed s6-rc-with-update with InstallSources false")
	}

	wantRuns := [][]string{
		{"mkdir", "-p", "/output/etc/s6-linux-init", "/output/etc/s6-rc/compiled", "/output/usr/sbin"},
		{"s6-linux-init-maker", "-f", "/build/s6init-skel", "-d", "/dev", "/output/etc/s6-linux-init/current"},
		{"cp", "-a", "/output/etc/s6-linux-init/current/bin/.", "/output/usr/sbin"},
		{"s6-rc-compile", "/output/etc/s6-rc/compiled/current", "/build/s6-rc-source"},
	}
	if len(ctx.runs) != len(wantRuns) {
		t.Fatalf("Run calls = %v, want %v", ctx.runs, wantRuns)
	}
	for i := range wantRuns {
		if !slices.Equal(ctx.runs[i], wantRuns[i]) {
			t.Errorf("Run[%d] = %v, want %v", i, ctx.runs[i], wantRuns[i])
		}
	}

	b.InstallSources = true
	ctx = newFakeContext()
	if err := b.Evaluate(ctx); err != nil {
		t.Fatalf("Evaluate with sources: %v", err)
	}
	if !slices.ContainsFunc(ctx.installSysroot, func(p build.Pkg) bool { return p.Name() == "s6-rc-with-update" }) {
		t.Error("Evaluate did not install s6-rc-with-update with InstallSources true")
	}
	if len(ctx.runs) != len(wantRuns)+1 {
		t.Errorf("Run calls with sources = %v", ctx.runs)
	} else {
		want := []string{"cp", "-a", "/build/s6-rc-source", "/output/etc/s6-rc/source"}
		if !slices.Equal(ctx.runs[len(ctx.runs)-1], want) {
			t.Errorf("last Run = %v, want %v", ctx.runs[len(ctx.runs)-1], want)
		}
	}
}

type recordedInputFS struct {
	target string
	fsys   fs.FS
}

type fakeContext struct {
	installBuild   []build.Pkg
	installSysroot []build.Pkg
	runs           [][]string
	inputs         []recordedInputFS
	env            map[string]string
}

func newFakeContext() *fakeContext {
	return &fakeContext{env: map[string]string{}}
}

func (c *fakeContext) InstallBuild(pkg build.Pkg)   { c.installBuild = append(c.installBuild, pkg) }
func (c *fakeContext) InstallSysroot(pkg build.Pkg) { c.installSysroot = append(c.installSysroot, pkg) }
func (c *fakeContext) InputPkg(build.Pkg, string) (string, error) {
	return "", nil
}
func (c *fakeContext) InputString(string, string) (string, error) { return "", nil }
func (c *fakeContext) InputBlob([]byte, string) (string, error)   { return "", nil }
func (c *fakeContext) InputFile(string, string) (string, error)   { return "", nil }
func (c *fakeContext) InputFS(fsys fs.FS, target string) (string, error) {
	c.inputs = append(c.inputs, recordedInputFS{target: target, fsys: fsys})
	return path.Join("/build", target), nil
}
func (c *fakeContext) WritableInputPkg(build.Pkg, string) (string, error) { return "", nil }
func (c *fakeContext) WritableInputString(string, string) (string, error) { return "", nil }
func (c *fakeContext) WritableInputBlob([]byte, string) (string, error)   { return "", nil }
func (c *fakeContext) WritableInputFile(string, string) (string, error)   { return "", nil }
func (c *fakeContext) WritableInputFS(fs.FS, string) (string, error)      { return "", nil }
func (c *fakeContext) SetEnv(name, value string)                          { c.env[name] = value }
func (c *fakeContext) Symlink(string, string)                             {}
func (c *fakeContext) Output() string                                     { return "/output" }
func (c *fakeContext) WorkDir() string                                    { return "/build" }
func (c *fakeContext) JobServer() string                                  { return "/tmp/jobserver" }
func (c *fakeContext) Run(desc string, command ...string) error {
	c.runs = append(c.runs, slices.Clone(command))
	return nil
}
func (c *fakeContext) RunAt(desc, workingDir string, command ...string) error {
	return c.Run(desc, command...)
}
func (c *fakeContext) SetRootWritable() error { return nil }
