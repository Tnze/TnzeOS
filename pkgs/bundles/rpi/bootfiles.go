package rpi

import (
	"fmt"
	"path/filepath"
	"strconv"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/license"
)

// BootFile describes one file copied from a package output into the boot
// partition.
type BootFile struct {
	// Pkg is the package whose output contains the file.
	Pkg build.Pkg
	// Src is the slash-separated path of the file relative to Pkg's output.
	Src string
	// Dst is the slash-separated path of the file relative to the boot
	// partition root.
	Dst string
}

// BootFilesPkg assembles the contents of a Raspberry Pi FAT boot partition.
// It is variant-independent: the caller supplies the firmware file list, the
// kernel and device tree files, and the config.txt / cmdline.txt content.
type BootFilesPkg struct {
	Firmware      build.Pkg
	FirmwareFiles []string
	Files         []BootFile

	Initramfs     build.Pkg
	InitramfsFile string

	CoreUtils build.Pkg

	ConfigTxt string
	Cmdline   string

	PkgName    string
	PkgVersion string
}

// Name implements [build.Pkg].
func (p *BootFilesPkg) Name() string {
	if p.PkgName != "" {
		return p.PkgName
	}
	return "boot-files"
}

// Version implements [build.Pkg].
func (p *BootFilesPkg) Version() string {
	if p.PkgVersion != "" {
		return p.PkgVersion
	}
	return "1"
}

// Category implements [build.Pkg].
func (p *BootFilesPkg) Category() build.PkgCategory { return build.CategoryDefault }

// Components implements [compliance.ComponentPkg].
func (p *BootFilesPkg) Components() []license.Component {
	return []license.Component{license.ProjectComponent()}
}

// Evaluate implements [build.Pkg].
func (p *BootFilesPkg) Evaluate(ctx build.BuildContext) error {
	if p.Firmware == nil || p.Initramfs == nil || p.CoreUtils == nil {
		return fmt.Errorf("rpi: BootFilesPkg requires Firmware, Initramfs and CoreUtils")
	}
	if len(p.FirmwareFiles) == 0 {
		return fmt.Errorf("rpi: BootFilesPkg requires at least one firmware file")
	}
	if p.ConfigTxt == "" || p.Cmdline == "" {
		return fmt.Errorf("rpi: BootFilesPkg requires ConfigTxt and Cmdline")
	}
	initramfsFile := p.InitramfsFile
	if initramfsFile == "" {
		initramfsFile = bootInitramfsFile
	}

	ctx.InstallBuild(p.CoreUtils)

	type mountedPkg struct {
		pkg build.Pkg
		dir string
	}
	var mounted []mountedPkg
	mount := func(pkg build.Pkg, name string) (string, error) {
		if pkg == nil {
			return "", fmt.Errorf("rpi: BootFilesPkg input package is nil")
		}
		for _, m := range mounted {
			if m.pkg == pkg {
				return m.dir, nil
			}
		}
		dir, err := ctx.InputPkg(pkg, name)
		if err != nil {
			return "", err
		}
		mounted = append(mounted, mountedPkg{pkg: pkg, dir: dir})
		return dir, nil
	}

	firmwareDir, err := mount(p.Firmware, "firmware")
	if err != nil {
		return err
	}
	initramfsDir, err := mount(p.Initramfs, "initramfs")
	if err != nil {
		return err
	}
	configFile, err := ctx.InputString(p.ConfigTxt, "config.txt")
	if err != nil {
		return err
	}
	cmdlineFile, err := ctx.InputString(p.Cmdline, "cmdline.txt")
	if err != nil {
		return err
	}

	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")

	out := ctx.Output()
	for i, name := range p.FirmwareFiles {
		if name == "" {
			return fmt.Errorf("rpi: BootFilesPkg has an empty firmware file name")
		}
		rel := filepath.FromSlash(name)
		dst := filepath.Join(out, rel)
		if parent := filepath.Dir(dst); parent != out {
			if err := ctx.Run("mkdir-firmware-"+strconv.Itoa(i), "mkdir", "-p", parent); err != nil {
				return err
			}
		}
		if err := ctx.Run("install-firmware-"+strconv.Itoa(i), "cp",
			filepath.Join(firmwareDir, "boot", rel),
			dst,
		); err != nil {
			return err
		}
	}

	for i, f := range p.Files {
		if f.Pkg == nil || f.Src == "" || f.Dst == "" {
			return fmt.Errorf("rpi: BootFilesPkg file %d requires Pkg, Src and Dst", i)
		}
		dir, err := mount(f.Pkg, "file-input-"+strconv.Itoa(len(mounted)))
		if err != nil {
			return err
		}
		dst := filepath.Join(out, filepath.FromSlash(f.Dst))
		if parent := filepath.Dir(dst); parent != out {
			if err := ctx.Run("mkdir-file-"+strconv.Itoa(i), "mkdir", "-p", parent); err != nil {
				return err
			}
		}
		if err := ctx.Run("install-file-"+strconv.Itoa(i), "cp",
			filepath.Join(dir, filepath.FromSlash(f.Src)),
			dst,
		); err != nil {
			return err
		}
	}

	if err := ctx.Run("install-initramfs", "cp",
		filepath.Join(initramfsDir, filepath.FromSlash(initramfsFile)),
		filepath.Join(out, filepath.FromSlash(initramfsFile)),
	); err != nil {
		return err
	}
	if err := ctx.Run("install-config", "cp",
		configFile,
		filepath.Join(out, "config.txt"),
	); err != nil {
		return err
	}
	return ctx.Run("install-cmdline", "cp",
		cmdlineFile,
		filepath.Join(out, "cmdline.txt"),
	)
}

var _ build.Pkg = (*BootFilesPkg)(nil)
