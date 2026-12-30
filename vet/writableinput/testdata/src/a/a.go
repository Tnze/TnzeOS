package a

import (
	"os"
	"path/filepath"

	"github.com/Tnze/TnzeOS/build"
)

type Pkg struct {
	Source   build.Pkg
	Firmware build.Pkg
}

func (p *Pkg) BadCopySourceToWorkDir(ctx build.BuildContext) error {
	src, err := ctx.InputPkg(p.Source, "source")
	if err != nil {
		return err
	}
	workSrc := filepath.Join(ctx.WorkDir(), "gzip-src")
	return ctx.Run("copy-src", "cp", "-a", src, workSrc) // want `input mounted with ctx\.InputPkg is copied with cp; use ctx\.WritableInputPkg`
}

func (p *Pkg) BadCopySourceRelative(ctx build.BuildContext) error {
	src, err := ctx.InputFS(os.DirFS("."), "module-src")
	if err != nil {
		return err
	}
	return ctx.Run("copy-src", "cp", "-a", src+"/.", "src") // want `input mounted with ctx\.InputFS is copied with cp; use ctx\.WritableInputFS`
}

func (p *Pkg) BadCopyDerived(ctx build.BuildContext) error {
	src, err := ctx.InputPkg(p.Source, "source")
	if err != nil {
		return err
	}
	gzipC := filepath.Join(src, "gzip.c")
	return ctx.RunAt("copy-src", ctx.WorkDir(), "cp", gzipC, "gzip.c") // want `input mounted with ctx\.InputPkg is copied with cp; use ctx\.WritableInputPkg`
}

func (p *Pkg) BadCopySlice(ctx build.BuildContext) error {
	src, err := ctx.InputPkg(p.Source, "source")
	if err != nil {
		return err
	}
	return ctx.Run("copy-src", []string{"cp", "-a", src, "src"}...) // want `input mounted with ctx\.InputPkg is copied with cp; use ctx\.WritableInputPkg`
}

func (p *Pkg) GoodCopyWritable(ctx build.BuildContext) error {
	src, err := ctx.WritableInputPkg(p.Source, "source")
	if err != nil {
		return err
	}
	return ctx.Run("copy-src", "cp", "-a", src+"/.", ctx.WorkDir())
}

func (p *Pkg) GoodReadOnlyNoCopy(ctx build.BuildContext) error {
	src, err := ctx.InputPkg(p.Source, "source")
	if err != nil {
		return err
	}
	return ctx.Run("configure", filepath.Join(src, "configure"))
}

func (p *Pkg) GoodPackToOutput(ctx build.BuildContext) error {
	firmware, err := ctx.InputPkg(p.Firmware, "firmware")
	if err != nil {
		return err
	}
	out := ctx.Output()
	return ctx.Run("install", "cp", filepath.Join(firmware, "boot", "bootcode.bin"), filepath.Join(out, "bootcode.bin"))
}

func (p *Pkg) GoodAppendPackToOutput(ctx build.BuildContext) error {
	firmware, err := ctx.InputPkg(p.Firmware, "firmware")
	if err != nil {
		return err
	}
	return ctx.Run("merge", append([]string{"cp", "-a"}, firmware, ctx.Output())...)
}
