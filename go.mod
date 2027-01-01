module github.com/Tnze/TnzeOS

go 1.27.3

require (
	github.com/google/btree v1.1.3
	github.com/google/go-github/v93 v93.0.0
	github.com/google/licenseclassifier/v2 v2.0.0
	github.com/klauspost/compress v1.18.0
	github.com/lmittmann/tint v1.2.1
	github.com/mattn/go-isatty v0.0.24
	github.com/ulikunitz/xz v0.5.15
	golang.org/x/net v0.65.0
	golang.org/x/sys v0.51.0
	golang.org/x/tools v0.52.0
)

require (
	github.com/davecgh/go-spew v1.1.1 // indirect
	github.com/google/go-querystring v1.2.0 // indirect
	github.com/sergi/go-diff v1.1.0 // indirect
	golang.org/x/mod v0.42.0 // indirect
	golang.org/x/sync v0.24.0 // indirect
)

ignore (
	./target
	./target2
)
