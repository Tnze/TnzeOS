package writableinput

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

func TestWritableInput(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), Analyzer, "a")
}
