package compliance

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strconv"

	"github.com/Tnze/TnzeOS/build"
)

type depRole uint8

const (
	depBuild depRole = iota + 1
	depSysroot
	depInput
)

type declaredDep struct {
	role depRole
	pkg  build.Pkg
}

type declaredDepKey struct {
	role depRole
	pkg  build.Pkg
}

// recordContext implements build.BuildContext by recording dependencies and
// ignoring build commands. It lets the compliance layer walk a package graph
// without touching build/exec.
type recordContext struct {
	checkDep func(build.Pkg) error

	deps        []declaredDep
	seen        map[declaredDepKey]struct{}
	usedTargets map[string]struct{}
	err         error
}

func newRecordContext(checkDep func(build.Pkg) error) *recordContext {
	return &recordContext{
		checkDep:    checkDep,
		seen:        make(map[declaredDepKey]struct{}),
		usedTargets: make(map[string]struct{}),
	}
}

var _ build.BuildContext = (*recordContext)(nil)

func (c *recordContext) setErr(err error) {
	if c.err == nil {
		c.err = err
	}
}

func (c *recordContext) addDep(role depRole, pkg build.Pkg) {
	pkg = normalizePkg(pkg)
	if pkg == nil {
		c.setErr(errors.New("nil package declared as dependency"))
		return
	}
	if c.checkDep != nil {
		if err := c.checkDep(pkg); err != nil {
			c.setErr(fmt.Errorf("dependency %s-%s: %w", pkg.Name(), pkg.Version(), err))
			return
		}
	}
	key := declaredDepKey{role: role, pkg: pkg}
	if _, ok := c.seen[key]; ok {
		return
	}
	c.seen[key] = struct{}{}
	c.deps = append(c.deps, declaredDep{role: role, pkg: pkg})
}

func (c *recordContext) InstallBuild(pkg build.Pkg) {
	c.addDep(depBuild, pkg)
}

func (c *recordContext) InstallSysroot(pkg build.Pkg) {
	c.addDep(depSysroot, pkg)
}

func (c *recordContext) addInput(srcDep build.Pkg, target string) (string, error) {
	if c.err != nil {
		return "", c.err
	}
	if srcDep != nil {
		c.addDep(depInput, srcDep)
		if c.err != nil {
			return "", c.err
		}
	}
	base := path.Base(target)
	if base == "/" || base == "." {
		err := fmt.Errorf("invalid input target %q", target)
		c.setErr(err)
		return "", err
	}
	dst := target
	if path.IsAbs(dst) {
		dst = path.Clean(dst)
	} else {
		dst = path.Join("/build", dst)
	}
	for i := 1; ; i++ {
		if _, taken := c.usedTargets[dst]; !taken {
			break
		}
		dst = path.Join(path.Dir(dst), base+"."+strconv.Itoa(i))
	}
	c.usedTargets[dst] = struct{}{}
	return dst, nil
}

func (c *recordContext) InputPkg(pkg build.Pkg, target string) (string, error) {
	pkg = normalizePkg(pkg)
	if pkg == nil {
		c.setErr(errors.New("nil package input"))
		return "", c.err
	}
	return c.addInput(pkg, target)
}

func (c *recordContext) InputString(content, target string) (string, error) {
	return c.addInput(nil, target)
}

func (c *recordContext) InputBlob(data []byte, target string) (string, error) {
	return c.addInput(nil, target)
}

func (c *recordContext) InputFile(filePath, target string) (string, error) {
	return c.addInput(nil, target)
}

func (c *recordContext) InputFS(fsys fs.FS, target string) (string, error) {
	return c.addInput(nil, target)
}

func (c *recordContext) WritableInputPkg(pkg build.Pkg, target string) (string, error) {
	return c.InputPkg(pkg, target)
}

func (c *recordContext) WritableInputString(content, target string) (string, error) {
	return c.addInput(nil, target)
}

func (c *recordContext) WritableInputBlob(data []byte, target string) (string, error) {
	return c.addInput(nil, target)
}

func (c *recordContext) WritableInputFile(filePath, target string) (string, error) {
	return c.addInput(nil, target)
}

func (c *recordContext) WritableInputFS(fsys fs.FS, target string) (string, error) {
	return c.addInput(nil, target)
}

func (c *recordContext) SetEnv(name, value string) {}

func (c *recordContext) Symlink(target, linkName string) {}

func (c *recordContext) Output() string { return "/output" }

func (c *recordContext) WorkDir() string { return "/build" }

func (c *recordContext) JobServer() string { return "/tmp/jobserver" }

func (c *recordContext) Run(desc string, command ...string) error {
	return c.RunAt(desc, "", command...)
}

func (c *recordContext) RunAt(desc string, workingDir string, command ...string) error {
	if len(command) == 0 {
		err := errors.New("invalid command")
		c.setErr(err)
		return err
	}
	return nil
}

func (c *recordContext) SetRootWritable() error { return nil }

func (c *recordContext) finish() ([]declaredDep, error) {
	if c.err != nil {
		return nil, c.err
	}
	return c.deps, nil
}
