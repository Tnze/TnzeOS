// Build the host prebuilt packages from source and publish them as tarballs.
package main

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/build/exec"
	"github.com/Tnze/TnzeOS/pkgs/clzip"
	"github.com/Tnze/TnzeOS/pkgs/gnu"
	"github.com/Tnze/TnzeOS/pkgs/gnu/binutils"
	"github.com/Tnze/TnzeOS/pkgs/gnu/gcc"
	"github.com/Tnze/TnzeOS/pkgs/gnu/glibc"
	"github.com/Tnze/TnzeOS/pkgs/gnu/gmp"
	"github.com/Tnze/TnzeOS/pkgs/gnu/mpc"
	"github.com/Tnze/TnzeOS/pkgs/gnu/mpfr"
	"github.com/Tnze/TnzeOS/pkgs/linux"
	"github.com/Tnze/TnzeOS/pkgs/prebuilt"
	"github.com/Tnze/TnzeOS/pkgs/rsync"
	"github.com/Tnze/TnzeOS/pkgs/source"
)

// publication pairs a package built from source with the prebuilt identity it
// is published under.
type publication struct {
	Built build.Pkg
	As    build.Pkg
}

func main() {
	slog.SetLogLoggerLevel(slog.LevelInfo)

	prebuilts := prebuiltPkgs()
	pubs, err := publications(&prebuilts)
	if err != nil {
		slog.Error("Failed to prepare bootstrap packages", "err", err)
		os.Exit(1)
	}

	j, err := exec.NewJobServer()
	if err != nil {
		slog.Error("Failed to create job server", "err", err)
		os.Exit(1)
	}
	for i := 0; i < runtime.NumCPU(); i++ {
		j.Increase('+')
	}

	executor := exec.NewBubbleWrapExecutor(j, "target")
	ctx := context.Background()

	// One pack package per prebuilt identity. Each one consumes exactly one
	// built package through BuildContext.Input and writes a separate tarball,
	// so the prebuilt packages stay independent.
	packs := make([]build.Pkg, len(pubs))
	for i, p := range pubs {
		task := &prebuilt.PackPkg{Built: p.Built, As: p.As}
		if err := build.Fill(task, &prebuilts); err != nil {
			slog.Error("Failed to prepare pack task", "name", p.As.Descriptor().Name, "err", err)
			os.Exit(1)
		}
		packs[i] = task
	}

	// Build and pack the whole bootstrap set as one dependency graph so the
	// executor can schedule independent tasks in parallel.
	all := &bootstrapPkg{pkgs: packs}
	// The aggregate package has no output of its own. Remove its marker so each
	// run walks the dependency graph and re-checks every task, instead of
	// skipping the whole set when only the aggregate output exists.
	os.RemoveAll(filepath.Join("target", all.Descriptor().Category.Name(), build.FullName(all)))

	slog.Info("Building and packing bootstrap packages", "count", len(packs))
	if err := executor.Build(ctx, all); err != nil {
		slog.Error("Failed to build bootstrap packages", "err", err)
		os.Exit(1)
	}

	if err := os.MkdirAll("target/dist", 0o755); err != nil {
		slog.Error("Failed to create dist dir", "err", err)
		os.Exit(1)
	}
	for i, p := range pubs {
		name := build.FullName(p.As)
		src := filepath.Join("target", "out", build.FullName(packs[i]), name+".tar.gz")
		dst := filepath.Join("target", "dist", name+".tar.gz")
		if err := publishFile(src, dst); err != nil {
			slog.Error("Failed to publish tarball", "name", p.As.Descriptor().Name, "err", err)
			os.Exit(1)
		}
		slog.Info("Packed prebuilt", "name", p.As.Descriptor().Name, "archive", dst)
	}
}

// publishFile exposes a packed tarball in the dist directory without removing
// it from the pack task output, so a cached rerun still finds it.
func publishFile(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	if err := os.Remove(dst); err != nil && !os.IsNotExist(err) {
		return err
	}
	if err := os.Link(src, dst); err == nil {
		return nil
	}

	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// bootstrapPkg is a synthetic package whose runtime dependencies are the whole
// bootstrap set. Building it lets the executor schedule every package in one
// dependency graph instead of building them one by one.
type bootstrapPkg struct {
	pkgs []build.Pkg
}

// Descriptor implements [build.Pkg].
func (b *bootstrapPkg) Descriptor() *build.PkgDesc {
	return &build.PkgDesc{
		Name:        "bootstrap",
		Version:     "1.0.0",
		Category:    build.CategoryDefault,
		RuntimeDeps: b.pkgs,
	}
}

// Evaluate implements [build.Pkg].
func (b *bootstrapPkg) Evaluate(build.BuildContext) error { return nil }

var _ build.Pkg = (*bootstrapPkg)(nil)

// publications builds the package graph for the bootstrap set. Packages are
// built with the existing prebuilts as the host toolchain and are published
// under their prebuilt identities.
func publications(prebuilts *HostPrebuiltPkgs) ([]publication, error) {
	providers := []any{prebuilts}

	headers, err := newHeaders(providers)
	if err != nil {
		return nil, err
	}

	binutilsPkg, err := newBinutils(providers)
	if err != nil {
		return nil, err
	}

	gmpPkg, err := newGMP(providers)
	if err != nil {
		return nil, err
	}
	mpfrPkg, err := newMPFR(providers, gmpPkg)
	if err != nil {
		return nil, err
	}
	mpcPkg, err := newMPC(providers, gmpPkg, mpfrPkg)
	if err != nil {
		return nil, err
	}

	glibcPkg, err := newGLibC(providers, headers)
	if err != nil {
		return nil, err
	}

	gccPkg, err := newGCC(providers, headers, glibcPkg, gmpPkg, mpfrPkg, mpcPkg)
	if err != nil {
		return nil, err
	}

	makePkg, err := newConfigure(providers, "make", "4.4.1", "dl/make-4.4.1.tar.lz",
		"--prefix=/usr")
	if err != nil {
		return nil, err
	}
	bashPkg, err := newConfigure(providers, "bash", "5.3", "dl/bash-5.3.tar.gz",
		"--prefix=/usr", "--disable-nls")
	if err != nil {
		return nil, err
	}
	coreutilsPkg, err := newConfigure(providers, "coreutils", "9.12", "dl/coreutils-9.12.tar.xz",
		"--prefix=/usr", "--disable-nls")
	if err != nil {
		return nil, err
	}
	sedPkg, err := newConfigure(providers, "sed", "4.10", "dl/sed-4.10.tar.xz",
		"--prefix=/usr", "--disable-nls")
	if err != nil {
		return nil, err
	}
	gawkPkg, err := newConfigure(providers, "gawk", "5.4.1", "dl/gawk-5.4.1.tar.xz",
		"--prefix=/usr", "--disable-nls")
	if err != nil {
		return nil, err
	}
	grepPkg, err := newConfigure(providers, "grep", "3.12", "dl/grep-3.12.tar.xz",
		"--prefix=/usr", "--disable-nls")
	if err != nil {
		return nil, err
	}
	m4Pkg, err := newConfigure(providers, "m4", "1.4.21", "dl/m4-1.4.21.tar.xz",
		"--prefix=/usr", "--disable-nls")
	if err != nil {
		return nil, err
	}
	bisonPkg, err := newConfigure(providers, "bison", "3.8", "dl/bison-3.8.tar.lz",
		"--prefix=/usr", "--disable-nls")
	if err != nil {
		return nil, err
	}
	tarPkg, err := newConfigure(providers, "tar", "1.35", "dl/tar-1.35.tar.xz",
		"--prefix=/usr", "--disable-nls")
	if err != nil {
		return nil, err
	}
	gzipPkg, err := newConfigure(providers, "gzip", "1.15", "dl/gzip-1.15.tar.xz",
		"--prefix=/usr", "--disable-nls")
	if err != nil {
		return nil, err
	}
	xzPkg, err := newConfigure(providers, "xz", "5.6.4", "dl/xz-5.6.4.tar.xz",
		"--prefix=/usr", "--disable-nls", "--disable-doc")
	if err != nil {
		return nil, err
	}
	lzipPkg, err := newLZip(providers)
	if err != nil {
		return nil, err
	}
	findutilsPkg, err := newConfigure(providers, "findutils", "4.11.0", "dl/findutils-4.11.0.tar.xz",
		"--prefix=/usr", "--disable-nls")
	if err != nil {
		return nil, err
	}
	diffutilsPkg, err := newConfigure(providers, "diffutils", "3.12", "dl/diffutils-3.12.tar.xz",
		"--prefix=/usr", "--disable-nls")
	if err != nil {
		return nil, err
	}

	return []publication{
		{Built: headers, As: &prebuilts.LinuxHeaders},
		{Built: binutilsPkg, As: &prebuilts.BinUtils},
		{Built: gmpPkg, As: &prebuilts.GMP},
		{Built: mpfrPkg, As: &prebuilts.MPFR},
		{Built: mpcPkg, As: &prebuilts.MPC},
		{Built: glibcPkg, As: &prebuilts.GLibC},
		{Built: gccPkg, As: &prebuilts.GCC},
		{Built: makePkg, As: &prebuilts.Make},
		{Built: bashPkg, As: &prebuilts.Bash},
		{Built: coreutilsPkg, As: &prebuilts.CoreUtils},
		{Built: sedPkg, As: &prebuilts.Sed},
		{Built: gawkPkg, As: &prebuilts.Awk},
		{Built: grepPkg, As: &prebuilts.Grep},
		{Built: m4Pkg, As: &prebuilts.M4},
		{Built: bisonPkg, As: &prebuilts.Bison},
		{Built: tarPkg, As: &prebuilts.Tar},
		{Built: gzipPkg, As: &prebuilts.GZip},
		{Built: xzPkg, As: &prebuilts.XZ},
		{Built: lzipPkg, As: &prebuilts.LZip},
		{Built: findutilsPkg, As: &prebuilts.FindUtils},
		{Built: diffutilsPkg, As: &prebuilts.DiffUtils},
	}, nil
}

func newHeaders(providers []any) (*linux.HeaderPkg, error) {
	linuxSrc, err := fillSource("linux", "7.3.1", "dl/linux-7.3.1.tar.xz", providers)
	if err != nil {
		return nil, err
	}
	rsyncSrc, err := fillSource("rsync", "3.5.2", "dl/rsync-3.5.2.tar.gz", providers)
	if err != nil {
		return nil, err
	}

	rsyncPkg := &rsync.RsyncPkg{Source: rsyncSrc}
	if err := build.Fill(rsyncPkg, providers...); err != nil {
		return nil, fmt.Errorf("fill rsync: %w", err)
	}

	// The kernel's headers_install target uses rsync.
	headers := &linux.HeaderPkg{
		Source: linuxSrc,
		Arch:   "x86",
		Rsync:  rsyncPkg,
	}
	if err := build.Fill(headers, providers...); err != nil {
		return nil, fmt.Errorf("fill linux-headers: %w", err)
	}
	return headers, nil
}

func newBinutils(providers []any) (*binutils.BinutilsPkg, error) {
	src, err := fillSource("binutils", "2.47", "dl/binutils-2.47.tar.lz", providers)
	if err != nil {
		return nil, err
	}
	pkg := &binutils.BinutilsPkg{Source: src}
	if err := build.Fill(pkg, providers...); err != nil {
		return nil, fmt.Errorf("fill binutils: %w", err)
	}
	return pkg, nil
}

func newGMP(providers []any) (*gmp.GMPPkg, error) {
	src, err := fillSource("gmp", "6.3.0", "dl/gmp-6.3.0.tar.xz", providers)
	if err != nil {
		return nil, err
	}
	pkg := &gmp.GMPPkg{Source: src}
	if err := build.Fill(pkg, providers...); err != nil {
		return nil, fmt.Errorf("fill gmp: %w", err)
	}
	return pkg, nil
}

func newMPFR(providers []any, gmpPkg build.Pkg) (*mpfr.MPFRPkg, error) {
	src, err := fillSource("mpfr", "4.2.2", "dl/mpfr-4.2.2.tar.xz", providers)
	if err != nil {
		return nil, err
	}
	pkg := &mpfr.MPFRPkg{Source: src, GMP: gmpPkg}
	if err := build.Fill(pkg, providers...); err != nil {
		return nil, fmt.Errorf("fill mpfr: %w", err)
	}
	return pkg, nil
}

func newMPC(providers []any, gmpPkg, mpfrPkg build.Pkg) (*mpc.MPCPkg, error) {
	src, err := fillSource("mpc", "1.4.0", "dl/mpc-1.4.0.tar.xz", providers)
	if err != nil {
		return nil, err
	}
	pkg := &mpc.MPCPkg{Source: src, GMP: gmpPkg, MPFR: mpfrPkg}
	if err := build.Fill(pkg, providers...); err != nil {
		return nil, fmt.Errorf("fill mpc: %w", err)
	}
	return pkg, nil
}

func newGLibC(providers []any, headers build.Pkg) (*glibc.GLibCPkg, error) {
	src, err := fillSource("glibc", "2.44", "dl/glibc-2.44.tar.xz", providers)
	if err != nil {
		return nil, err
	}
	pkg := &glibc.GLibCPkg{
		Source:        src,
		KernelHeaders: headers,
		LibDir:        "/usr/lib64",
	}
	if err := build.Fill(pkg, providers...); err != nil {
		return nil, fmt.Errorf("fill glibc: %w", err)
	}
	return pkg, nil
}

func newGCC(
	providers []any,
	headers, libc, gmpPkg, mpfrPkg, mpcPkg build.Pkg,
) (*gcc.GCCPkg, error) {
	src, err := fillSource("gcc", "16.2.0", "dl/gcc-16.2.0.tar.xz", providers)
	if err != nil {
		return nil, err
	}
	pkg := &gcc.GCCPkg{
		Source:       src,
		LibC:         libc,
		LinuxHeaders: headers,
		GMP:          gmpPkg,
		MPFR:         mpfrPkg,
		MPC:          mpcPkg,
	}
	if err := build.Fill(pkg, providers...); err != nil {
		return nil, fmt.Errorf("fill gcc: %w", err)
	}
	return pkg, nil
}

func newLZip(providers []any) (*clzip.ClzipPkg, error) {
	src, err := fillSource("clzip", "1.16", "dl/clzip-1.16.tar.gz", providers)
	if err != nil {
		return nil, err
	}
	pkg := &clzip.ClzipPkg{Source: src}
	if err := build.Fill(pkg, providers...); err != nil {
		return nil, fmt.Errorf("fill lzip: %w", err)
	}
	return pkg, nil
}

func newConfigure(providers []any, name, version, path string, args ...string) (*gnu.ConfigurePkg, error) {
	src, err := fillSource(name, version, path, providers)
	if err != nil {
		return nil, err
	}
	pkg := &gnu.ConfigurePkg{
		Source:        src,
		Name:          name,
		ConfigureArgs: args,
	}
	if err := build.Fill(pkg, providers...); err != nil {
		return nil, fmt.Errorf("fill %s: %w", name, err)
	}
	return pkg, nil
}

func fillSource(name, version, path string, providers []any) (*source.SourcePkg, error) {
	src := &source.SourcePkg{Name: name, Version: version, Path: path}
	if err := build.Fill(src, providers...); err != nil {
		return nil, fmt.Errorf("fill source %s: %w", name, err)
	}
	return src, nil
}
