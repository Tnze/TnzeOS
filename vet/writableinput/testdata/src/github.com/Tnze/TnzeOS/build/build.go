package build

type Pkg interface{}

type BuildContext interface {
	InputPkg(pkg Pkg, target string) (string, error)
	InputString(content, target string) (string, error)
	InputBlob(data []byte, target string) (string, error)
	InputFile(path, target string) (string, error)
	InputFS(fsys any, target string) (string, error)

	WritableInputPkg(pkg Pkg, target string) (string, error)
	WritableInputFS(fsys any, target string) (string, error)

	Output() string
	WorkDir() string
	Run(desc string, command ...string) error
	RunAt(desc, workingDir string, command ...string) error
}
