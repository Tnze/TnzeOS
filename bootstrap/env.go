package bootstrap

import "github.com/Tnze/TnzeOS/desc"

func Bootstrap(host, target string) *desc.Task {
	return &desc.Task{
		RootDir: []desc.RootDirEntry{
			{Type: desc.RootDirEntryOverlay, Dst: "/usr/", Src: "out/gcc/"},
			{Type: desc.RootDirEntryRO, Dst: "/src/", Src: "dl/gcc/"},
		},
	}
}
