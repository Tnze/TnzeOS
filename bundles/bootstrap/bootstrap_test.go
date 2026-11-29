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
	checkPublications(t, pubs)
}

func checkPublications(t *testing.T, pubs []Publication) {
	t.Helper()
	if len(pubs) == 0 {
		t.Fatal("bundle has no publications")
	}
	for _, p := range pubs {
		if p.Built == nil || p.As == nil {
			t.Fatalf("incomplete publication: %+v", p)
		}
	}
}
