package a

import _ "embed"

var onceInEvaluate = []string{"--prefix=/usr"} // want `package-level variable onceInEvaluate is only used by a single package's Evaluate; declare it locally inside Evaluate`

var repeatedInEvaluate = []string{"--disable-nls"} // want `package-level variable repeatedInEvaluate is only used by a single package's Evaluate; declare it locally inside Evaluate`

var inHelperMethod = []string{"--with-foo"} // want `package-level variable inHelperMethod is only used by a single package's Evaluate; declare it locally inside Evaluate`

var sharedBetweenEvaluates = []string{"--shared"}

var usedOutsideEvaluate = []string{"--global"}

var usedByNonPackageType = []string{"--utils"}

var usedInPackageFunction = []string{"--func"}

const constInEvaluate = "--const"

//go:embed a.txt
var embeddedInEvaluate string

type Pkg struct{}

func (p *Pkg) Evaluate() error {
	_ = onceInEvaluate
	_ = repeatedInEvaluate
	_ = repeatedInEvaluate
	_ = p.args()
	_ = sharedBetweenEvaluates
	_ = usedOutsideEvaluate
	_ = embeddedInEvaluate
	_ = constInEvaluate
	return helper()
}

func (p *Pkg) args() []string { return inHelperMethod }

type OtherPkg struct{}

func (p *OtherPkg) Evaluate() error {
	_ = sharedBetweenEvaluates
	return nil
}

func helper() error {
	_ = usedOutsideEvaluate
	_ = usedInPackageFunction
	return nil
}

type util struct{}

func (util) Run() {
	_ = usedByNonPackageType
}
