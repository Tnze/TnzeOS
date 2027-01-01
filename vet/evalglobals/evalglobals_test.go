package evalglobals

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

func TestEvalGlobals(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), Analyzer, "a")
}
