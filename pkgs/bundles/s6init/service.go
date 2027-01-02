package s6init

import (
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing/fstest"
	"time"
)

const defaultBundleName = "default"

type service interface {
	serviceName() string
	dependencies() []string
	validateDefinition() error
	writeSource(m fstest.MapFS)
}

type envVar struct {
	name  string
	value string
}

// LongrunService describes a supervised long-running service.
type LongrunService struct {
	name string

	deps      []string
	env       []envVar
	command   []string
	script    string
	hasScript bool
	notifyFD  int
	timeout   time.Duration
}

// DependOn adds strong service dependencies.
func (s *LongrunService) DependOn(names ...string) *LongrunService {
	s.deps = append(s.deps, names...)
	return s
}

// Environment sets an environment variable for the service. It is made
// available through the service's env directory.
func (s *LongrunService) Environment(name, value string) *LongrunService {
	s.env = append(s.env, envVar{name: name, value: value})
	return s
}

// Command configures the service's run command. The command is emitted as an
// execline script.
func (s *LongrunService) Command(argv ...string) *LongrunService {
	s.command = slices.Clone(argv)
	s.script = ""
	s.hasScript = false
	return s
}

// Script configures the raw contents of the service's run script.
func (s *LongrunService) Script(script string) *LongrunService {
	s.script = script
	s.command = nil
	s.hasScript = true
	return s
}

// NotificationFD configures the readiness notification file descriptor.
func (s *LongrunService) NotificationFD(fd int) *LongrunService {
	s.notifyFD = fd
	return s
}

// TimeoutFinish configures the timeout for the service's finish script.
func (s *LongrunService) TimeoutFinish(d time.Duration) *LongrunService {
	s.timeout = d
	return s
}

func (s *LongrunService) serviceName() string    { return s.name }
func (s *LongrunService) dependencies() []string { return s.deps }

func (s *LongrunService) validateDefinition() error {
	if !s.hasScript && len(s.command) == 0 {
		return fmt.Errorf("s6init: longrun service %q has no command", s.name)
	}
	if s.hasScript {
		if strings.TrimSpace(s.script) == "" {
			return fmt.Errorf("s6init: longrun service %q has an empty script", s.name)
		}
		if err := checkNoNUL("script", s.script); err != nil {
			return fmt.Errorf("s6init: longrun service %q: %w", s.name, err)
		}
	}
	for _, arg := range s.command {
		if err := checkNoNUL("command argument", arg); err != nil {
			return fmt.Errorf("s6init: longrun service %q: %w", s.name, err)
		}
	}
	if s.notifyFD < 0 {
		return fmt.Errorf("s6init: longrun service %q has a negative notification fd", s.name)
	}
	if s.timeout < 0 {
		return fmt.Errorf("s6init: longrun service %q has a negative finish timeout", s.name)
	}
	seenEnv := make(map[string]struct{}, len(s.env))
	for _, e := range s.env {
		if err := validateEnvVar(e); err != nil {
			return fmt.Errorf("s6init: longrun service %q: %w", s.name, err)
		}
		if _, ok := seenEnv[e.name]; ok {
			return fmt.Errorf("s6init: longrun service %q: duplicate environment variable %q", s.name, e.name)
		}
		seenEnv[e.name] = struct{}{}
	}
	return nil
}

func (s *LongrunService) writeSource(m fstest.MapFS) {
	addFSDir(m, s.name)
	addFSFile(m, s.name+"/type", 0o644, "longrun\n")
	addFSFile(m, s.name+"/run", 0o755, s.runScript())
	if s.notifyFD > 0 {
		addFSFile(m, s.name+"/notification-fd", 0o644, strconv.Itoa(s.notifyFD)+"\n")
	}
	if s.timeout > 0 {
		addFSFile(m, s.name+"/timeout-finish", 0o644, strconv.FormatInt(s.timeout.Milliseconds(), 10)+"\n")
	}
	writeDependencies(m, s.name, s.deps)
	if len(s.env) > 0 {
		addFSDir(m, s.name+"/env")
		env := slices.Clone(s.env)
		sort.Slice(env, func(i, j int) bool { return env[i].name < env[j].name })
		for _, e := range env {
			addFSFile(m, s.name+"/env/"+e.name, 0o644, e.value+"\n")
		}
	}
}

func (s *LongrunService) runScript() string {
	if s.hasScript {
		return s.script
	}
	if len(s.env) > 0 {
		argv := append([]string{"s6-envdir", "./env"}, s.command...)
		return "#!/usr/bin/execlineb -P\n" + execlineWords(argv) + "\n"
	}
	return "#!/usr/bin/execlineb -P\n" + execlineWords(s.command) + "\n"
}

// OneshotService describes a oneshot service.
type OneshotService struct {
	name string

	deps          []string
	upScript      string
	hasUpScript   bool
	downScript    string
	hasDownScript bool
	upCommand     []string
	downCommand   []string
}

// DependOn adds strong service dependencies.
func (s *OneshotService) DependOn(names ...string) *OneshotService {
	s.deps = append(s.deps, names...)
	return s
}

// Up configures the service's up command.
func (s *OneshotService) Up(argv ...string) *OneshotService {
	s.upCommand = slices.Clone(argv)
	s.upScript = ""
	s.hasUpScript = false
	return s
}

// Down configures the service's down command.
func (s *OneshotService) Down(argv ...string) *OneshotService {
	s.downCommand = slices.Clone(argv)
	s.downScript = ""
	s.hasDownScript = false
	return s
}

// UpScript configures the raw contents of the service's up script.
func (s *OneshotService) UpScript(script string) *OneshotService {
	s.upScript = script
	s.upCommand = nil
	s.hasUpScript = true
	return s
}

// DownScript configures the raw contents of the service's down script.
func (s *OneshotService) DownScript(script string) *OneshotService {
	s.downScript = script
	s.downCommand = nil
	s.hasDownScript = true
	return s
}

func (s *OneshotService) serviceName() string    { return s.name }
func (s *OneshotService) dependencies() []string { return s.deps }

func (s *OneshotService) validateDefinition() error {
	if !s.hasUpScript && len(s.upCommand) == 0 {
		return fmt.Errorf("s6init: oneshot service %q has no up command", s.name)
	}
	if s.hasUpScript {
		if strings.TrimSpace(s.upScript) == "" {
			return fmt.Errorf("s6init: oneshot service %q has an empty up script", s.name)
		}
		if err := checkNoNUL("up script", s.upScript); err != nil {
			return fmt.Errorf("s6init: oneshot service %q: %w", s.name, err)
		}
	}
	for _, arg := range s.upCommand {
		if err := checkNoNUL("up argument", arg); err != nil {
			return fmt.Errorf("s6init: oneshot service %q: %w", s.name, err)
		}
	}
	if s.hasDownScript {
		if err := checkNoNUL("down script", s.downScript); err != nil {
			return fmt.Errorf("s6init: oneshot service %q: %w", s.name, err)
		}
	}
	for _, arg := range s.downCommand {
		if err := checkNoNUL("down argument", arg); err != nil {
			return fmt.Errorf("s6init: oneshot service %q: %w", s.name, err)
		}
	}
	return nil
}

func (s *OneshotService) writeSource(m fstest.MapFS) {
	addFSDir(m, s.name)
	addFSFile(m, s.name+"/type", 0o644, "oneshot\n")
	addFSFile(m, s.name+"/up", 0o755, s.upContent())
	if s.hasDownScript || len(s.downCommand) > 0 {
		addFSFile(m, s.name+"/down", 0o755, s.downContent())
	}
	writeDependencies(m, s.name, s.deps)
}

func (s *OneshotService) upContent() string {
	if s.hasUpScript {
		return ensureTrailingNewline(s.upScript)
	}
	return execlineWords(s.upCommand) + "\n"
}

func (s *OneshotService) downContent() string {
	if s.hasDownScript {
		return ensureTrailingNewline(s.downScript)
	}
	return execlineWords(s.downCommand) + "\n"
}

func ensureTrailingNewline(s string) string {
	if strings.HasSuffix(s, "\n") {
		return s
	}
	return s + "\n"
}

func writeDependencies(m fstest.MapFS, name string, deps []string) {
	if len(deps) == 0 {
		return
	}
	unique := make(map[string]struct{}, len(deps))
	for _, dep := range deps {
		unique[dep] = struct{}{}
	}
	names := make([]string, 0, len(unique))
	for dep := range unique {
		names = append(names, dep)
	}
	sort.Strings(names)
	addFSDir(m, name+"/dependencies.d")
	for _, dep := range names {
		addFSFile(m, name+"/dependencies.d/"+dep, 0o644, "")
	}
}

func addFSDir(m fstest.MapFS, path string) {
	m[path] = &fstest.MapFile{Mode: fs.ModeDir | 0o755}
}

func addFSFile(m fstest.MapFS, path string, mode fs.FileMode, content string) {
	m[path] = &fstest.MapFile{Mode: mode, Data: []byte(content)}
}

func validateServiceName(name string) error {
	if name == "" {
		return errors.New("s6init: service name is empty")
	}
	if name == "." || name == ".." {
		return fmt.Errorf("s6init: invalid service name %q", name)
	}
	if strings.HasPrefix(name, ".") {
		return fmt.Errorf("s6init: service name %q must not start with a dot", name)
	}
	if strings.ContainsAny(name, "/\n\x00") {
		return fmt.Errorf("s6init: invalid service name %q", name)
	}
	if strings.HasPrefix(name, "s6rc-") || strings.HasPrefix(name, "s6-rc-") {
		return fmt.Errorf("s6init: service name %q uses a reserved prefix", name)
	}
	if name == defaultBundleName {
		return fmt.Errorf("s6init: service name %q is reserved for the default bundle", name)
	}
	return nil
}

func validateEnvVar(e envVar) error {
	if e.name == "" || strings.ContainsAny(e.name, "/=\x00") {
		return fmt.Errorf("invalid environment variable name %q", e.name)
	}
	if err := checkNoNUL("environment variable value", e.value); err != nil {
		return err
	}
	return nil
}

func checkNoNUL(what, value string) error {
	if strings.ContainsRune(value, '\x00') {
		return fmt.Errorf("%s contains a NUL character", what)
	}
	return nil
}

func cloneCommand(argv []string) ([]string, error) {
	if len(argv) == 0 {
		return nil, errors.New("command is empty")
	}
	if argv[0] == "" {
		return nil, errors.New("command program is empty")
	}
	for _, arg := range argv {
		if err := checkNoNUL("command argument", arg); err != nil {
			return nil, err
		}
	}
	return slices.Clone(argv), nil
}

func (b *S6InitBundle) sortedServices() []service {
	services := slices.Clone(b.services)
	sort.Slice(services, func(i, j int) bool {
		return services[i].serviceName() < services[j].serviceName()
	})
	return services
}

func (b *S6InitBundle) validateServices() error {
	byName := make(map[string]service, len(b.services))
	for _, svc := range b.services {
		byName[svc.serviceName()] = svc
	}
	services := b.sortedServices()
	for _, svc := range services {
		if err := svc.validateDefinition(); err != nil {
			return err
		}
		for _, dep := range svc.dependencies() {
			if err := validateServiceName(dep); err != nil {
				return fmt.Errorf("s6init: service %q: %w", svc.serviceName(), err)
			}
			if _, ok := byName[dep]; !ok {
				return fmt.Errorf("s6init: service %q depends on unknown service %q", svc.serviceName(), dep)
			}
		}
	}

	const (
		unvisited = iota
		visiting
		visited
	)
	state := make(map[string]int, len(services))
	var visit func(name string) error
	visit = func(name string) error {
		switch state[name] {
		case visited:
			return nil
		case visiting:
			return fmt.Errorf("s6init: dependency cycle involving service %q", name)
		}
		state[name] = visiting
		svc := byName[name]
		deps := slices.Clone(svc.dependencies())
		sort.Strings(deps)
		for _, dep := range deps {
			if err := visit(dep); err != nil {
				return err
			}
		}
		state[name] = visited
		return nil
	}
	for _, svc := range services {
		if err := visit(svc.serviceName()); err != nil {
			return err
		}
	}
	return nil
}

func (b *S6InitBundle) serviceSourceFS() (fstest.MapFS, error) {
	m := fstest.MapFS{}
	services := b.sortedServices()
	for _, svc := range services {
		svc.writeSource(m)
	}

	addFSDir(m, defaultBundleName)
	addFSFile(m, defaultBundleName+"/type", 0o644, "bundle\n")
	addFSDir(m, defaultBundleName+"/contents.d")
	for _, svc := range services {
		addFSFile(m, defaultBundleName+"/contents.d/"+svc.serviceName(), 0o644, "")
	}
	return m, nil
}

// execlineWords renders argv as an execlineb instruction.
func execlineWords(argv []string) string {
	var b strings.Builder
	for i, arg := range argv {
		if i > 0 {
			b.WriteByte(' ')
		}
		b.WriteByte('"')
		for _, r := range arg {
			switch r {
			case '\\':
				b.WriteString(`\\`)
			case '"':
				b.WriteString(`\"`)
			case '\n':
				b.WriteString(`\n`)
			case '\r':
				b.WriteString(`\r`)
			case '\t':
				b.WriteString(`\t`)
			default:
				b.WriteRune(r)
			}
		}
		b.WriteByte('"')
	}
	return b.String()
}

func foregroundInstruction(argv []string) string {
	return "foreground { " + execlineWords(argv) + " }"
}
