package glibc

import "github.com/Tnze/TnzeOS/desc"

// https://ftp.gnu.org/gnu/glibc/glibc-2.44.tar.xz

// Deps:
//  make		>=4.0
//  gcc			>=12.1
//  binutils	>=2.39
//  textinfo	>=4.7
//  awk			>=3.1.2
//  bison		>=2.7
//  perl5		(test only)
//  sed			>=3.02
//  python		>=3.4
//  PExpect		>=4.0
//  python-abnf	2.2.0
//  gdb			>=7.8
//  autoconf	>=2.72
//  gettext		>=0.10.36

func Build() *desc.Task {
	return &desc.Task{
		Name:         "glibc",
		Dependencies: []*desc.Task{},
		EnvVars: map[string]string{
			"PATH": "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin",
		},
		Command: []string{},
		RootDir: []desc.RootDirEntry{
			{Type: desc.RootDirEntryOverlay, Dst: "/usr", Src: "out/coreutils-0.12.0/usr"},
			{Type: desc.RootDirEntryOverlay, Dst: "/usr", Src: "out/bash-5.3/usr"},
			{Type: desc.RootDirEntryOverlay, Dst: "/usr", Src: "out/gcc/usr"},
			{Type: desc.RootDirEntryOverlay, Dst: "/usr", Src: "out/sed-4.10/usr"},
			{Type: desc.RootDirEntryOverlay, Dst: "/usr", Src: "out/grep-3.12/usr"},

			{Type: desc.RootDirEntryOverlay, Dst: "/usr", Src: "out/glibc-2.44/usr"},
			{Type: desc.RootDirEntryRO, Dst: "/etc", Src: "out/glibc-2.44/etc"},
			{Type: desc.RootDirEntryOverlay, Dst: "/lib64", Src: "out/glibc-2.44/lib64"},
			{Type: desc.RootDirEntryRO, Dst: "/sbin", Src: "out/glibc-2.44/sbin"},
			{Type: desc.RootDirEntryRO, Dst: "/var", Src: "out/glibc-2.44/var"},

			// SymLinks
			{Type: desc.RootDirEntrySymLink, Dst: "/bin", Src: "/usr/bin"},
			{Type: desc.RootDirEntrySymLink, Dst: "/sbin", Src: "/usr/sbin"},
			{Type: desc.RootDirEntrySymLink, Dst: "/lib", Src: "/usr/lib"},
			{Type: desc.RootDirEntrySymLink, Dst: "/lib64", Src: "/usr/lib64"},

			{Type: desc.RootDirEntryRO, Dst: "/src", Src: "dl/bash-5.3"},
			{Type: desc.RootDirEntryOut, Dst: "/build", Src: "build/bash-5.3-test"},
			{Type: desc.RootDirEntryOut, Dst: "/out", Src: "out/bash-5.3-test"},
		},
	}
}
