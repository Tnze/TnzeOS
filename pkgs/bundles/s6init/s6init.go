// Package s6init provides a package framework for an s6-based system.
//
// NewS6Init returns an S6InitBundle that generates the s6-linux-init instance
// and the s6-rc compiled service database. Users add longrun and oneshot
// services through AddLongrun and AddOneshot, and can insert custom commands
// into the generated rc.init and rc.shutdown scripts with AddInitCommand and
// AddShutdownCommand.
package s6init

import (
	"errors"
	"fmt"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/build/source"
	"github.com/Tnze/TnzeOS/license"
	"github.com/Tnze/TnzeOS/pkgs/build/gnu"
	"github.com/Tnze/TnzeOS/pkgs/build/skarnet"
)

// S6InitBundle is the s6 system configuration package. It implements
// build.Pkg and represents a bundle that is installed as a whole.
type S6InitBundle struct {
	// PkgName overrides the package name. The default is "s6init".
	PkgName string
	// PkgVersion overrides the package version. The default is "1".
	PkgVersion string
	// InstallSources keeps /etc/s6-rc/source in the output and includes
	// s6-rc-update in the runtime s6-rc package. It is false by default.
	InstallSources bool

	hostSkalibs     build.Pkg
	hostExecline    build.Pkg
	hostS6          build.Pkg
	hostS6LinuxInit build.Pkg
	hostS6RC        build.Pkg
	coreUtils       build.Pkg

	targetSkalibs        build.Pkg
	targetExecline       build.Pkg
	targetS6             build.Pkg
	targetS6LinuxInit    build.Pkg
	targetS6RC           build.Pkg
	targetS6RCWithUpdate build.Pkg

	services         []service
	serviceNames     map[string]struct{}
	initCommands     [][]string
	shutdownCommands [][]string
}

// NewS6Init resolves the skarnet.org packages and returns a configuration
// package for an s6-based system targeting targetTriplet.
//
// hostPkgs supplies the build tools and toolchains. targetPkgs supplies the
// target sysroot base packages such as the C library and kernel headers.
// skarnet packages for both the host architecture (build-time tools) and the
// target architecture (runtime dependencies) are built from source.
func NewS6Init(
	hostPkgs, targetPkgs build.PkgProvider,
	sourceManager *source.SourceManager,
	targetTriplet string,
) (*S6InitBundle, error) {
	if hostPkgs == nil {
		return nil, errors.New("s6init: hostPkgs is nil")
	}
	if targetPkgs == nil {
		return nil, errors.New("s6init: targetPkgs is nil")
	}
	if sourceManager == nil {
		return nil, errors.New("s6init: sourceManager is nil")
	}
	targetTriplet = strings.TrimSpace(targetTriplet)
	if targetTriplet == "" {
		return nil, errors.New("s6init: target triplet is empty")
	}

	hostTriplet := gnu.TargetTriplet(runtime.GOARCH)
	hostTriplets := gnu.PlatformTriplets{Build: hostTriplet, Host: hostTriplet, Target: hostTriplet}
	targetTriplets := gnu.PlatformTriplets{Build: hostTriplet, Host: targetTriplet, Target: targetTriplet}

	var targetSkarnet []build.Pkg
	targetProvider := func() build.PkgProvider {
		return build.MultiProvider{build.SimpleProvider(targetSkarnet), targetPkgs}
	}

	targetSkalibs, err := skarnet.SkalibsFromSource(hostPkgs, targetProvider(), sourceManager, targetTriplets)
	if err != nil {
		return nil, fmt.Errorf("s6init: resolve target skalibs: %w", err)
	}
	targetSkarnet = append(targetSkarnet, targetSkalibs)

	targetExecline, err := skarnet.ExeclineFromSource(hostPkgs, targetProvider(), sourceManager, targetTriplets)
	if err != nil {
		return nil, fmt.Errorf("s6init: resolve target execline: %w", err)
	}
	targetSkarnet = append(targetSkarnet, targetExecline)

	targetS6, err := skarnet.S6FromSource(hostPkgs, targetProvider(), sourceManager, targetTriplets)
	if err != nil {
		return nil, fmt.Errorf("s6init: resolve target s6: %w", err)
	}
	targetSkarnet = append(targetSkarnet, targetS6)

	targetS6LinuxInit, err := skarnet.S6LinuxInitFromSource(hostPkgs, targetProvider(), sourceManager, targetTriplets)
	if err != nil {
		return nil, fmt.Errorf("s6init: resolve target s6-linux-init: %w", err)
	}
	targetSkarnet = append(targetSkarnet, targetS6LinuxInit)

	targetS6RC, err := skarnet.S6RCFromSource(hostPkgs, targetProvider(), sourceManager, targetTriplets)
	if err != nil {
		return nil, fmt.Errorf("s6init: resolve target s6-rc: %w", err)
	}
	targetS6RC.ExcludeUpdate = true
	targetS6RCWithUpdate := *targetS6RC
	targetS6RCWithUpdate.ExcludeUpdate = false

	var hostSkarnet []build.Pkg
	hostProvider := func() build.PkgProvider {
		return build.MultiProvider{build.SimpleProvider(hostSkarnet), hostPkgs}
	}

	hostSkalibs, err := skarnet.SkalibsFromSource(hostPkgs, hostProvider(), sourceManager, hostTriplets)
	if err != nil {
		return nil, fmt.Errorf("s6init: resolve host skalibs: %w", err)
	}
	hostSkarnet = append(hostSkarnet, hostSkalibs)

	hostExecline, err := skarnet.ExeclineFromSource(hostPkgs, hostProvider(), sourceManager, hostTriplets)
	if err != nil {
		return nil, fmt.Errorf("s6init: resolve host execline: %w", err)
	}
	hostSkarnet = append(hostSkarnet, hostExecline)

	hostS6, err := skarnet.S6FromSource(hostPkgs, hostProvider(), sourceManager, hostTriplets)
	if err != nil {
		return nil, fmt.Errorf("s6init: resolve host s6: %w", err)
	}
	hostSkarnet = append(hostSkarnet, hostS6)

	hostS6LinuxInit, err := skarnet.S6LinuxInitFromSource(hostPkgs, hostProvider(), sourceManager, hostTriplets)
	if err != nil {
		return nil, fmt.Errorf("s6init: resolve host s6-linux-init: %w", err)
	}
	hostSkarnet = append(hostSkarnet, hostS6LinuxInit)

	hostS6RC, err := skarnet.S6RCFromSource(hostPkgs, hostProvider(), sourceManager, hostTriplets)
	if err != nil {
		return nil, fmt.Errorf("s6init: resolve host s6-rc: %w", err)
	}

	var coreUtils build.Pkg
	if err := build.Assign(&coreUtils, hostPkgs, "coreutils"); err != nil {
		return nil, fmt.Errorf("s6init: resolve coreutils: %w", err)
	}

	return &S6InitBundle{
		hostSkalibs:          hostSkalibs,
		hostExecline:         hostExecline,
		hostS6:               hostS6,
		hostS6LinuxInit:      hostS6LinuxInit,
		hostS6RC:             hostS6RC,
		coreUtils:            coreUtils,
		targetSkalibs:        targetSkalibs,
		targetExecline:       targetExecline,
		targetS6:             targetS6,
		targetS6LinuxInit:    targetS6LinuxInit,
		targetS6RC:           targetS6RC,
		targetS6RCWithUpdate: &targetS6RCWithUpdate,
		serviceNames:         make(map[string]struct{}),
	}, nil
}

// Name implements [build.Pkg].
func (b *S6InitBundle) Name() string {
	if b.PkgName != "" {
		return b.PkgName
	}
	return "s6init"
}

// Version implements [build.Pkg].
func (b *S6InitBundle) Version() string {
	if b.PkgVersion != "" {
		return b.PkgVersion
	}
	return "1"
}

// Category implements [build.Pkg].
func (b *S6InitBundle) Category() build.PkgCategory { return build.CategoryDefault }

// Components implements [compliance.ComponentPkg].
func (b *S6InitBundle) Components() []license.Component {
	return []license.Component{license.ProjectComponent()}
}

// AddLongrun registers a longrun service and returns the object used to
// configure it.
func (b *S6InitBundle) AddLongrun(name string) (*LongrunService, error) {
	if err := b.checkNewServiceName(name); err != nil {
		return nil, err
	}
	svc := &LongrunService{name: name}
	b.services = append(b.services, svc)
	b.serviceNames[name] = struct{}{}
	return svc, nil
}

// AddOneshot registers a oneshot service and returns the object used to
// configure it.
func (b *S6InitBundle) AddOneshot(name string) (*OneshotService, error) {
	if err := b.checkNewServiceName(name); err != nil {
		return nil, err
	}
	svc := &OneshotService{name: name}
	b.services = append(b.services, svc)
	b.serviceNames[name] = struct{}{}
	return svc, nil
}

// AddInitCommand inserts a command into the generated rc.init script. Commands
// are executed after s6-rc initialization and before the default bundle is
// started, in the order they were added.
func (b *S6InitBundle) AddInitCommand(argv ...string) error {
	cmd, err := cloneCommand(argv)
	if err != nil {
		return fmt.Errorf("s6init: invalid init command: %w", err)
	}
	b.initCommands = append(b.initCommands, cmd)
	return nil
}

// AddShutdownCommand inserts a command into the generated rc.shutdown script.
// Commands are executed before the framework stops the services, in the order
// they were added.
func (b *S6InitBundle) AddShutdownCommand(argv ...string) error {
	cmd, err := cloneCommand(argv)
	if err != nil {
		return fmt.Errorf("s6init: invalid shutdown command: %w", err)
	}
	b.shutdownCommands = append(b.shutdownCommands, cmd)
	return nil
}

func (b *S6InitBundle) checkNewServiceName(name string) error {
	if err := validateServiceName(name); err != nil {
		return err
	}
	if b.serviceNames == nil {
		b.serviceNames = make(map[string]struct{})
	}
	if _, ok := b.serviceNames[name]; ok {
		return fmt.Errorf("s6init: service %q already exists", name)
	}
	return nil
}

// Evaluate implements [build.Pkg].
func (b *S6InitBundle) Evaluate(ctx build.BuildContext) error {
	if b.hostS6LinuxInit == nil || b.hostS6RC == nil || b.hostSkalibs == nil || b.hostExecline == nil || b.hostS6 == nil || b.coreUtils == nil {
		return errors.New("s6init: S6InitBundle must be created by NewS6Init")
	}
	if b.targetSkalibs == nil || b.targetExecline == nil || b.targetS6 == nil || b.targetS6LinuxInit == nil || b.targetS6RC == nil || b.targetS6RCWithUpdate == nil {
		return errors.New("s6init: S6InitBundle must be created by NewS6Init")
	}
	if err := b.validateServices(); err != nil {
		return err
	}

	ctx.InstallBuild(b.hostSkalibs)
	ctx.InstallBuild(b.hostExecline)
	ctx.InstallBuild(b.hostS6)
	ctx.InstallBuild(b.hostS6LinuxInit)
	ctx.InstallBuild(b.hostS6RC)
	ctx.InstallBuild(b.coreUtils)

	ctx.InstallSysroot(b.targetSkalibs)
	ctx.InstallSysroot(b.targetExecline)
	ctx.InstallSysroot(b.targetS6)
	ctx.InstallSysroot(b.targetS6LinuxInit)
	if b.InstallSources {
		ctx.InstallSysroot(b.targetS6RCWithUpdate)
	} else {
		ctx.InstallSysroot(b.targetS6RC)
	}

	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")

	skelPath, err := ctx.InputFS(b.skelFS(), "s6init-skel")
	if err != nil {
		return err
	}
	sourceFS, err := b.serviceSourceFS()
	if err != nil {
		return err
	}
	sourcePath, err := ctx.InputFS(sourceFS, "s6-rc-source")
	if err != nil {
		return err
	}

	out := ctx.Output()
	s6LinuxInitDir := filepath.Join(out, "etc", "s6-linux-init")
	currentDir := filepath.Join(s6LinuxInitDir, "current")
	s6RCDir := filepath.Join(out, "etc", "s6-rc")
	compiledDir := filepath.Join(s6RCDir, "compiled", "current")
	sbinDir := filepath.Join(out, "usr", "sbin")

	if err := ctx.Run("mkdir", "mkdir", "-p",
		s6LinuxInitDir,
		filepath.Join(s6RCDir, "compiled"),
		sbinDir,
	); err != nil {
		return err
	}
	if err := ctx.Run("s6-linux-init-maker", "s6-linux-init-maker",
		"-f", skelPath,
		"-d", "/dev",
		currentDir,
	); err != nil {
		return err
	}
	if err := ctx.Run("install-sbin", "cp", "-a", filepath.Join(currentDir, "bin")+"/.", sbinDir); err != nil {
		return err
	}
	if err := ctx.Run("s6-rc-compile", "s6-rc-compile", compiledDir, sourcePath); err != nil {
		return err
	}
	if b.InstallSources {
		if err := ctx.Run("install-s6-rc-source", "cp", "-a", sourcePath, filepath.Join(s6RCDir, "source")); err != nil {
			return err
		}
	}
	return nil
}

var _ build.Pkg = (*S6InitBundle)(nil)
