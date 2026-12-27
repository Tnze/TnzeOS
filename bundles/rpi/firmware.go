package rpi

import (
	"path/filepath"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/pkgs/source"
)

// FirmwarePkg installs the Raspberry Pi boot firmware from the
// raspberrypi/firmware release archive. The output mirrors the archive:
// boot/ contains bootcode.bin, start.elf, fixup.dat and the other firmware
// files.
type FirmwarePkg struct {
	Source *source.SourcePkg
	Base   build.Pkg
}

// NewFirmware returns a Raspberry Pi firmware package for source.
func NewFirmware(source *source.SourcePkg, base build.Pkg) *FirmwarePkg {
	return &FirmwarePkg{Source: source, Base: base}
}

// Name implements [build.Pkg].
func (p *FirmwarePkg) Name() string { return "raspi-firmware" }

// Version implements [build.Pkg].
func (p *FirmwarePkg) Version() string { return p.Source.Version() }

// Category implements [build.Pkg].
func (p *FirmwarePkg) Category() build.PkgCategory { return build.CategoryDefault }

// Evaluate implements [build.Pkg].
func (p *FirmwarePkg) Evaluate(ctx build.BuildContext) error {
	ctx.InstallBuild(p.Base)
	src, err := ctx.InputPkg(p.Source, "source")
	if err != nil {
		return err
	}
	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	return ctx.Run("install-firmware", "cp", "-a", filepath.Join(src, "boot"), ctx.Output())
}

var _ build.Pkg = (*FirmwarePkg)(nil)
