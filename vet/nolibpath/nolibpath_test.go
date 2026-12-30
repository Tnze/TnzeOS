package nolibpath

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

func TestNoLDPathVariable(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), Analyzer, "a")
}
