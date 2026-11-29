package bootstrap

import (
	"testing"

	"github.com/Tnze/TnzeOS/bundles/common"
)

func TestNew(t *testing.T) {
	pubs, err := New(common.Prebuilt())
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if len(pubs) == 0 {
		t.Fatal("bootstrap bundle has no publications")
	}
	for _, p := range pubs {
		if p.Built == nil || p.As == nil {
			t.Fatalf("incomplete publication: %+v", p)
		}
	}
}
