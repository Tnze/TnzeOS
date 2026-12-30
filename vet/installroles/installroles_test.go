package installroles

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

func TestInstallRoles(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), Analyzer, "a")
}
