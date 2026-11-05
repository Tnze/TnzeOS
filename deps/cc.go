package deps

type CC interface {
	Pkg
	CC() string
}

type CXX interface {
	Pkg
	CXX() string
}
