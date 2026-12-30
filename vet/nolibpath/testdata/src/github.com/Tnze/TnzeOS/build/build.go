package build

type BuildContext interface {
	SetEnv(name, value string)
}
