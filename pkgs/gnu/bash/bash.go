package bash

import "github.com/Tnze/TnzeOS/desc"

// tnze-os:version TODO
const Version = "5.3"

/*
func init() {
	pkgs.RegistoryPkg("bash", NewBashPackage(Version))
	pkgs.RegistoryPkg("bash-host", NewBashPackage(Version))
}

func NewBashPackage(version string) pkgs.Package {
	// Source Code
	var pkg desc.Package
	pkg.Name = "bash"
	pkg.AddSourceHTTP(fmt.Sprintf("https://ftp.gnu.org/gnu/bash/bash-%s.tar.gz", version))
	pkg.AddSourceFTP(fmt.Sprintf("ftp://ftp.gnu.org/gnu/bash/bash-%s.tar.gz", version))

	// Unpack

	panic("TODO")
}
*/

func Build() *desc.Task {
	return &desc.Task{
		Name:         "bash",
		Dependencies: []*desc.Task{},
		EnvVars: map[string]string{
			"PATH": "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin",
		},
		Command: []string{
			"bash", "-c", "cd /build && /src/configure && make -j && make install DESTDIR=/out",
		},
		RootDir: []desc.RootDirEntry{
			{Type: desc.RootDirEntryOverlay, Dst: "/usr", Src: "out/coreutils-0.12.0/usr"},
			{Type: desc.RootDirEntryOverlay, Dst: "/usr", Src: "out/bash-5.3/usr"},
			{Type: desc.RootDirEntryOverlay, Dst: "/usr", Src: "out/gmp-6.3.0/usr"},
			{Type: desc.RootDirEntryOverlay, Dst: "/usr", Src: "out/mpfr-4.2.2/usr"},
			{Type: desc.RootDirEntryOverlay, Dst: "/usr", Src: "out/mpc-1.4.0/usr"},
			{Type: desc.RootDirEntryOverlay, Dst: "/usr", Src: "out/gcc/usr"},
			{Type: desc.RootDirEntryOverlay, Dst: "/usr", Src: "out/sed-4.10/usr"},
			{Type: desc.RootDirEntryOverlay, Dst: "/usr", Src: "out/grep-3.12/usr"},

			{Type: desc.RootDirEntryOverlay, Dst: "/usr", Src: "out/glibc-2.44/usr"},
			{Type: desc.RootDirEntryRO, Dst: "/etc", Src: "out/glibc-2.44/etc"},
			{Type: desc.RootDirEntryOverlay, Dst: "/lib64", Src: "out/glibc-2.44/lib64"},
			{Type: desc.RootDirEntryRO, Dst: "/sbin", Src: "out/glibc-2.44/sbin"},
			{Type: desc.RootDirEntryRO, Dst: "/var", Src: "out/glibc-2.44/var"},

			// {Type: desc.RootDirEntryOverlay, Dst: "/lib64", Src: "out/gcc-16.2/lib64"},

			// SymLinks
			{Type: desc.RootDirEntrySymLink, Dst: "/usr/lib", Src: "/usr/lib64"},
			{Type: desc.RootDirEntrySymLink, Dst: "/lib", Src: "/usr/lib"},
			{Type: desc.RootDirEntrySymLink, Dst: "/bin", Src: "/usr/bin"},
			// {Type: desc.RootDirEntrySymLink, MountingPoint: "/usr/bin/sh", Source: "/usr/bin/bash"},

			// Build
			{Type: desc.RootDirEntryRO, Dst: "/src", Src: "dl/bash-5.3"},
			{Type: desc.RootDirEntryOut, Dst: "/build", Src: "build/bash-5.3-test"},
			{Type: desc.RootDirEntryOut, Dst: "/out", Src: "out/bash-5.3-test"},
		},
	}
}
