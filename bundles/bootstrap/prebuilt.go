package main

import (
	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/pkgs/prebuilt"
)

// HostPrebuiltPkgs holds the prebuilt host tools that bootstrap this build and
// defines the identities that the bootstrap bundle publishes.
type HostPrebuiltPkgs struct {
	LinuxHeaders, GLibC, Bash                 prebuilt.PrebuiltPkg
	CoreUtils, BinUtils, FindUtils, DiffUtils prebuilt.PrebuiltPkg
	Sed, Awk, Grep, M4, Bison                 prebuilt.PrebuiltPkg

	Tar, GZip, LZip, XZ prebuilt.PrebuiltPkg

	GMP, MPFR, MPC prebuilt.PrebuiltPkg

	GCC, Make prebuilt.PrebuiltPkg
	ZLib      prebuilt.PrebuiltPkg
	Python    prebuilt.PrebuiltPkg

	LibFFI, NCurses, Readline, SQLite prebuilt.PrebuiltPkg
	BZip2, Zstd, GDBM, UtilLinux      prebuilt.PrebuiltPkg
	Perl, OpenSSL                     prebuilt.PrebuiltPkg

	Systemd prebuilt.PrebuiltPkg
}

func prebuiltPkgs() (pkgs HostPrebuiltPkgs) {
	pkgs.GLibC = prebuilt.PrebuiltPkg{Name: "glibc", Version: "2.44"}
	pkgs.Bash = prebuilt.PrebuiltPkg{Name: "bash", Version: "5.3", RuntimeDeps: []build.Pkg{&pkgs.GLibC}}
	pkgs.CoreUtils = prebuilt.PrebuiltPkg{Name: "coreutils", Version: "9.12", RuntimeDeps: []build.Pkg{&pkgs.GLibC}}
	pkgs.BinUtils = prebuilt.PrebuiltPkg{Name: "binutils", Version: "2.47", RuntimeDeps: []build.Pkg{&pkgs.GLibC}}
	pkgs.FindUtils = prebuilt.PrebuiltPkg{Name: "findutils", Version: "4.11.0", RuntimeDeps: []build.Pkg{&pkgs.GLibC}}
	pkgs.DiffUtils = prebuilt.PrebuiltPkg{Name: "diffutils", Version: "3.12", RuntimeDeps: []build.Pkg{&pkgs.GLibC}}
	pkgs.Sed = prebuilt.PrebuiltPkg{Name: "sed", Version: "4.10", RuntimeDeps: []build.Pkg{&pkgs.GLibC}}
	pkgs.Awk = prebuilt.PrebuiltPkg{Name: "gawk", Version: "5.4.1", RuntimeDeps: []build.Pkg{&pkgs.GLibC}}
	pkgs.Grep = prebuilt.PrebuiltPkg{Name: "grep", Version: "3.12", RuntimeDeps: []build.Pkg{&pkgs.GLibC}}
	pkgs.M4 = prebuilt.PrebuiltPkg{Name: "m4", Version: "1.4.21", RuntimeDeps: []build.Pkg{&pkgs.GLibC}}
	pkgs.Bison = prebuilt.PrebuiltPkg{Name: "bison", Version: "3.8", RuntimeDeps: []build.Pkg{&pkgs.GLibC}}

	pkgs.Tar = prebuilt.PrebuiltPkg{Name: "tar", Version: "1.35", RuntimeDeps: []build.Pkg{&pkgs.GLibC}}
	pkgs.GZip = prebuilt.PrebuiltPkg{Name: "gzip", Version: "1.15", RuntimeDeps: []build.Pkg{&pkgs.GLibC}}
	pkgs.XZ = prebuilt.PrebuiltPkg{Name: "xz", Version: "5.6.4", RuntimeDeps: []build.Pkg{&pkgs.GLibC}}
	pkgs.LZip = prebuilt.PrebuiltPkg{Name: "lzip", Version: "1.16", RuntimeDeps: []build.Pkg{&pkgs.GLibC}}

	pkgs.LinuxHeaders = prebuilt.PrebuiltPkg{Name: "linux-headers", Version: "7.3.1"}
	pkgs.GMP = prebuilt.PrebuiltPkg{Name: "gmp", Version: "6.3.0"}
	pkgs.MPFR = prebuilt.PrebuiltPkg{Name: "mpfr", Version: "4.2.2", RuntimeDeps: []build.Pkg{&pkgs.GMP}}
	pkgs.MPC = prebuilt.PrebuiltPkg{Name: "mpc", Version: "1.4.0", RuntimeDeps: []build.Pkg{&pkgs.MPFR}}
	pkgs.GCC = prebuilt.PrebuiltPkg{
		Name: "gcc", Version: "16.2.0",
		RuntimeDeps: []build.Pkg{
			&pkgs.GLibC, &pkgs.LinuxHeaders,
			&pkgs.GMP, &pkgs.MPFR, &pkgs.MPC,
		},
	}
	pkgs.Make = prebuilt.PrebuiltPkg{Name: "make", Version: "4.4.1", RuntimeDeps: []build.Pkg{&pkgs.GLibC}}
	pkgs.ZLib = prebuilt.PrebuiltPkg{Name: "zlib", Version: "1.4", RuntimeDeps: []build.Pkg{&pkgs.GLibC}}

	pkgs.LibFFI = prebuilt.PrebuiltPkg{Name: "libffi", Version: "3.8.2", RuntimeDeps: []build.Pkg{&pkgs.GLibC}}
	pkgs.NCurses = prebuilt.PrebuiltPkg{Name: "ncurses", Version: "6.6", RuntimeDeps: []build.Pkg{&pkgs.GLibC}}
	pkgs.Readline = prebuilt.PrebuiltPkg{Name: "readline", Version: "8.3", RuntimeDeps: []build.Pkg{&pkgs.GLibC, &pkgs.NCurses}}
	pkgs.SQLite = prebuilt.PrebuiltPkg{Name: "sqlite", Version: "3.54.1", RuntimeDeps: []build.Pkg{&pkgs.GLibC}}
	pkgs.BZip2 = prebuilt.PrebuiltPkg{Name: "bzip2", Version: "1.0.8", RuntimeDeps: []build.Pkg{&pkgs.GLibC}}
	pkgs.Zstd = prebuilt.PrebuiltPkg{Name: "zstd", Version: "1.6.0", RuntimeDeps: []build.Pkg{&pkgs.GLibC}}
	pkgs.GDBM = prebuilt.PrebuiltPkg{Name: "gdbm", Version: "1.26", RuntimeDeps: []build.Pkg{&pkgs.GLibC}}
	pkgs.UtilLinux = prebuilt.PrebuiltPkg{Name: "util-linux", Version: "2.42", RuntimeDeps: []build.Pkg{&pkgs.GLibC}}
	pkgs.Perl = prebuilt.PrebuiltPkg{Name: "perl", Version: "5.44.0", RuntimeDeps: []build.Pkg{&pkgs.GLibC}}
	pkgs.OpenSSL = prebuilt.PrebuiltPkg{Name: "openssl", Version: "4.1.0", RuntimeDeps: []build.Pkg{&pkgs.GLibC}}

	// The compression and crypto libraries are loaded with dlopen at runtime:
	// they are optional for booting, but journal compression and signature
	// verification need them.
	pkgs.Systemd = prebuilt.PrebuiltPkg{
		Name: "systemd", Version: "262.2",
		RuntimeDeps: []build.Pkg{
			&pkgs.GLibC, &pkgs.ZLib, &pkgs.XZ, &pkgs.Zstd, &pkgs.BZip2, &pkgs.OpenSSL,
		},
	}

	pkgs.Python = prebuilt.PrebuiltPkg{
		Name: "python", Version: "3.15.2",
		RuntimeDeps: []build.Pkg{
			&pkgs.GLibC, &pkgs.ZLib, &pkgs.XZ,
			&pkgs.LibFFI, &pkgs.NCurses, &pkgs.Readline, &pkgs.SQLite,
			&pkgs.BZip2, &pkgs.Zstd, &pkgs.GDBM, &pkgs.UtilLinux, &pkgs.OpenSSL,
		},
	}
	return
}
