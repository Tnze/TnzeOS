package make

import "github.com/Tnze/TnzeOS/desc"

// https://ftp.gnu.org/gnu/make/make-4.4.1.tar.lz

func Build() *desc.Task {
	return &desc.Task{
		Dependencies: []*desc.Task{},
		EnvVars: map[string]string{
			"PATH": "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin",
		},
		Command: []string{
			"ls",
		},
		RootDir: []desc.RootDirEntry{
			{Type: desc.RootDirEntryOverlay, Dst: "/usr", Src: "out/coreutils-0.12.0"},

			{Type: desc.RootDirEntryOverlay, Dst: "/usr", Src: "out/glibc-2.44/usr"},
			{Type: desc.RootDirEntryRO, Dst: "/etc", Src: "out/glibc-2.44/etc"},
			{Type: desc.RootDirEntryOverlay, Dst: "/lib64", Src: "out/glibc-2.44/lib64"},
			{Type: desc.RootDirEntryRO, Dst: "/sbin", Src: "out/glibc-2.44/sbin"},
			{Type: desc.RootDirEntryRO, Dst: "/var", Src: "out/glibc-2.44/var"},

			{Type: desc.RootDirEntryOverlay, Dst: "/lib64", Src: "out/gcc-16.2/lib64"},

			{Type: desc.RootDirEntrySymLink, Dst: "/usr/lib", Src: "/usr/lib64"},
			{Type: desc.RootDirEntrySymLink, Dst: "/lib", Src: "/usr/lib"},
		},
	}
}
