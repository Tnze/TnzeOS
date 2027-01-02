package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/build/source"
	"github.com/Tnze/TnzeOS/pkgs/build/gnu"
	"github.com/Tnze/TnzeOS/pkgs/build/linux"
	"github.com/Tnze/TnzeOS/pkgs/build/llvm"
	"github.com/Tnze/TnzeOS/pkgs/bundles/base"
	"github.com/Tnze/TnzeOS/pkgs/bundles/bootstrap"
)

type kernelOptions struct {
	Defconfig     string
	ConfigFile    string
	ConfigOptions []string
}

type localDirPkg struct {
	Dir  string
	Base build.Pkg
}

func (p *localDirPkg) Name() string                { return filepath.Base(filepath.Clean(p.Dir)) }
func (p *localDirPkg) Version() string             { return "1" }
func (p *localDirPkg) Category() build.PkgCategory { return build.CategoryDefault }

func (p *localDirPkg) Evaluate(ctx build.BuildContext) error {
	ctx.InstallBuild(p.Base)
	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	src, err := ctx.InputFS(os.DirFS(p.Dir), "module-src")
	if err != nil {
		return err
	}
	return ctx.Run("copy-module-source", "cp", "-a", src+"/.", ctx.Output())
}

var _ build.Pkg = (*localDirPkg)(nil)

func newKernelPkg(prebuilts *bootstrap.Bundle, sourceManager *source.SourceManager, arch string, opts kernelOptions) (*linux.KernelPkg, error) {
	host := gnu.TargetTriplet(runtime.GOARCH)
	targetTriplet := gnu.TargetTriplet(arch)

	var targetsToBuild []string
	for _, triple := range []string{host, targetTriplet} {
		backend := llvm.BackendForTriplet(triple)
		if backend == "" {
			return nil, fmt.Errorf("unsupported target triplet %s", triple)
		}
		if !slices.Contains(targetsToBuild, backend) {
			targetsToBuild = append(targetsToBuild, backend)
		}
	}

	hostTools, err := base.FromSource(prebuilts, sourceManager)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve host tools: %w", err)
	}
	hostPkgs := hostTools.HostPkgs()

	clangPkg, err := llvm.FromSource(hostPkgs, hostPkgs, sourceManager, host, targetsToBuild, []llvm.Target{
		{Triple: host},
		{Triple: targetTriplet},
	})
	if err != nil {
		return nil, fmt.Errorf("failed to resolve clang: %w", err)
	}

	linuxSrc, err := sourceManager.Fetch("linux")
	if err != nil {
		return nil, fmt.Errorf("failed to fetch linux source: %w", err)
	}
	kernelBase := hostTools.NewHostBase("kernel-base", clangPkg, hostTools.Elfutils, hostTools.OpenSSL)

	return &linux.KernelPkg{
		Source:        linuxSrc,
		Base:          kernelBase,
		Flex:          hostTools.Flex,
		BC:            hostTools.BC,
		Arch:          linux.ArchName(arch),
		Defconfig:     opts.Defconfig,
		ConfigFile:    opts.ConfigFile,
		ConfigOptions: opts.ConfigOptions,
		LLVM:          true,
	}, nil
}
