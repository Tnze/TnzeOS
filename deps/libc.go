package deps

type LibC interface {
	Pkg
	EtcDir() string
	VarDir() string
}
