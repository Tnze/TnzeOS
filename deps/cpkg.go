package deps

import "github.com/Tnze/TnzeOS/desc"

type Pkg interface {
	Task() *desc.Task

	UsrDir() string
}
