package main

import (
	"context"
	"flag"
	"log"
	"path/filepath"
	"runtime"

	"github.com/Tnze/TnzeOS/build/exec"
	"github.com/Tnze/TnzeOS/desc"
	"github.com/Tnze/TnzeOS/pkgs/gcc"
)

var target = flag.String("out", "target", "output path")

func main() {
	flag.Parse()

	// Build
	e := exec.NewExecutor(*target)
	j, err := exec.NewJobServer()
	if err != nil {
		log.Fatal(err)
	}
	defer j.Close()

	n := runtime.NumCPU()
	for i := 0; i < n; i++ {
		j.Increase('+')
	}

	gcc := gcc.Build("dl/gcc-16.2.0", "build/gcc-16.2.0", &gcc.Config{
		Build: "x86_64-pc-linux-gnu", Host: "x86_64-pc-linux-gnu", Target: "x86_64-pc-linux-gnu",

		TargetLibC:        PrebuiltLibC{Prebuilt: Prebuilt("out/glibc-2.44")},
		TargetLinuxHeader: Prebuilt("out/linux-7.3.1-headers"),
		GMP:               Prebuilt("out/gmp-6.3.0"),
		MPFR:              Prebuilt("out/mpfr-4.2.2"),
		MPC:               Prebuilt("out/mpc-1.4.0"),

		HostLibC:        PrebuiltLibC{Prebuilt: Prebuilt("out/glibc-2.44")},
		HostLinuxHeader: Prebuilt("out/linux-7.3.1-headers"),
		Bash:            Prebuilt("out/bash-5.3"),
		Sed:             Prebuilt("out/sed-4.10"),
		Awk:             Prebuilt("out/gawk-5.4.1"),
		Grep:            Prebuilt("out/grep-3.12"),
		Tar:             Prebuilt("out/tar-1.35"),
		M4:              Prebuilt("out/m4-1.4.21"),
		Flex:            Prebuilt("out/flex-2.6.4"),
		Bison:           Prebuilt("out/bison-3.8"),
		CoreUtils:       Prebuilt("out/coreutils-9.12"),
		BinUtils:        Prebuilt("out/binutils-2.47"),
		DiffUtils:       Prebuilt("out/diffutils-3.12"),
		FindUtils:       Prebuilt("out/findutils-4.11.0"),
		Make:            Prebuilt("out/make-4.4.1"),

		Compiler: PrebuiltGCC{
			Prebuilt: Prebuilt("out/gcc"),
		},
	})

	ctx := context.Background()
	err = e.Evaluate(ctx, j, gcc.Task())
	if err != nil {
		log.Fatal(err)
	}
}

type Prebuilt string

func (p Prebuilt) Task() *desc.Task { return nil }

func (p Prebuilt) UsrDir() string { return filepath.Join(string(p), "usr") }

type PrebuiltGCC struct {
	Prebuilt
}

func (p PrebuiltGCC) CC() string  { return "gcc" }
func (p PrebuiltGCC) CXX() string { return "g++" }

type PrebuiltLibC struct {
	Prebuilt
}

func (p PrebuiltLibC) EtcDir() string { return filepath.Join(string(p.Prebuilt), "etc") }
func (p PrebuiltLibC) VarDir() string { return filepath.Join(string(p.Prebuilt), "var") }
