package build

import (
	"hash"
)

type Task interface {
	Name() string
	Hash(hash.Hash)

	HostDeps() []Pkg
	Deps() []Pkg
	Source() Pkg

	HostBuilder() *HostBuilder
	Commands() [][]string
}

type NOOPTask struct {
	builder *HostBuilder
}

func NewNOOPTask(host *HostBuilder) *NOOPTask { return &NOOPTask{builder: host} }
func (n *NOOPTask) Name() string              { return "noop" }
func (n *NOOPTask) Hash(h hash.Hash)          { n.builder.Hash(h) }
func (n *NOOPTask) HostDeps() []Pkg           { return nil }
func (n *NOOPTask) Deps() []Pkg               { return nil }
func (n *NOOPTask) Source() Pkg               { return nil }
func (n *NOOPTask) HostBuilder() *HostBuilder { return n.builder }
func (n *NOOPTask) Commands() [][]string      { return nil }
