package gcc

import (
	"crypto/sha3"

	"github.com/Tnze/TnzeOS/deps"
	"github.com/Tnze/TnzeOS/desc"
)

// Host:
// libc, coreutils, binutils, findutils, bash, make
// gmp, mpfr, mpc

// Sysroot:
// None

type Config struct {
	Build, Host, Target string

	// Target Deps
	TargetLibC        deps.LibC
	TargetLinuxHeader CPackage
	GMP, MPFR, MPC    CPackage

	// HostDeps
	HostLibC                                  deps.LibC
	HostLinuxHeader                           CPackage
	Bash, Sed, Awk, Grep, Tar, M4             CPackage
	Flex, Bison                               CPackage
	CoreUtils, BinUtils, DiffUtils, FindUtils CPackage
	Make                                      CPackage

	Compiler interface {
		deps.CC
		deps.CXX
		CPackage
	}
}

type CPackage interface {
	deps.Pkg
	Task() *desc.Task
}

func Build(src, build string, config *Config) GCCPackage {
	var rootDir []desc.RootDirEntry
	var deps []*desc.Task

	targetPkgs := []CPackage{config.TargetLibC, config.TargetLinuxHeader, config.GMP, config.MPFR, config.MPC}
	for _, pkg := range targetPkgs {
		if task := pkg.Task(); task != nil {
			deps = append(deps, task)
		}
		rootDir = append(rootDir, desc.RootDirEntry{Type: desc.RootDirEntryOverlay, Dst: "/sysroot/usr", Src: pkg.UsrDir()})
	}
	rootDir = append(rootDir,
		desc.RootDirEntry{Type: desc.RootDirEntryTmpOverlay, Dst: "/sysroot/etc", Src: config.TargetLibC.EtcDir()},
		desc.RootDirEntry{Type: desc.RootDirEntryRO, Dst: "/sysroot/var", Src: config.TargetLibC.VarDir()},
	)

	hostPkgs := []CPackage{
		config.HostLibC, config.HostLinuxHeader,
		config.Bash, config.Sed, config.Awk, config.Grep, config.Tar, config.M4,
		config.Flex, config.Bison, config.CoreUtils, config.BinUtils, config.DiffUtils, config.FindUtils,
		config.Make, config.Compiler,
	}
	for _, pkg := range hostPkgs {
		if task := pkg.Task(); task != nil {
			deps = append(deps, task)
		}
		rootDir = append(rootDir, desc.RootDirEntry{Type: desc.RootDirEntryOverlay, Dst: "/usr", Src: pkg.UsrDir()})
	}
	rootDir = append(rootDir,
		desc.RootDirEntry{Type: desc.RootDirEntryTmpOverlay, Dst: "/etc", Src: config.HostLibC.EtcDir()},
		desc.RootDirEntry{Type: desc.RootDirEntryRO, Dst: "/var", Src: config.HostLibC.VarDir()},

		// hacking
		desc.RootDirEntry{Type: desc.RootDirEntryOverlay, Dst: "/usr", Src: "out/mpc-1.4.0/usr"},
		desc.RootDirEntry{Type: desc.RootDirEntryOverlay, Dst: "/usr", Src: "out/mpfr-4.2.2/usr"},
		desc.RootDirEntry{Type: desc.RootDirEntryOverlay, Dst: "/usr", Src: "out/gmp-6.3.0/usr"},
	)

	rootDir = append(rootDir,
		desc.RootDirEntry{Type: desc.RootDirEntryOut, Dst: "/build", Src: build},
		desc.RootDirEntry{Type: desc.RootDirEntryRO, Dst: "/src", Src: src},
	)

	rootDir = append(
		rootDir,
		desc.RootDirEntry{Type: desc.RootDirEntrySymLink, Dst: "/bin", Src: "/usr/bin"},
		desc.RootDirEntry{Type: desc.RootDirEntrySymLink, Dst: "/sbin", Src: "/usr/sbin"},
		desc.RootDirEntry{Type: desc.RootDirEntrySymLink, Dst: "/lib", Src: "/usr/lib"},
		desc.RootDirEntry{Type: desc.RootDirEntrySymLink, Dst: "/lib64", Src: "/usr/lib64"},
	)

	task := &desc.Task{
		Name:         "gcc",
		Dependencies: deps,
		RootDir:      rootDir,
		EnvVars: map[string]string{
			"PATH": "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin",
		},
		Command: []string{
			"/usr/bin/bash", "-c", "ldconfig && ldconfig -r /sysroot && " +
				"cd /build && /src/configure " +
				"--prefix=/usr " +
				"--with-sysroot=/sysroot " +
				"--disable-multilib " +
				"--build=" + config.Build + " " +
				"--host=" + config.Host + " " +
				"--target=" + config.Target + " " +
				"CC=" + config.Compiler.CC() + " " +
				"CXX=" + config.Compiler.CXX() + " && " +
				"make && " +
				"make install DESTDIR=/out",
		},
	}

	h := sha3.New256()
	task.Hash(h)
	hash := desc.TaskHash(h.Sum(nil))

	return GCCPackage{
		path: task.Name + "-" + hash.ShortString(),
		task: task,
	}
}

type GCCPackage struct {
	path string
	task *desc.Task
}

func (g *GCCPackage) Task() *desc.Task { return g.task }
