// Command vet runs the project's custom go vet analyzers.
//
// Build and run it as a vettool:
//
//	go build -o target/vet ./vet
//	go vet -vettool=target/vet ./...
package main

import (
	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/multichecker"
	"golang.org/x/tools/go/analysis/suite/fix"

	"github.com/Tnze/TnzeOS/vet/evalglobals"
	"github.com/Tnze/TnzeOS/vet/installroles"
	"github.com/Tnze/TnzeOS/vet/nolibpath"
	"github.com/Tnze/TnzeOS/vet/writableinput"
)

// analyzers is the list of checks run by this tool. New project rules are
// added as their own package under vet/ and registered here. fix.Suite is the
// analyzer suite behind go fix, also used by gopls for hint-level
// modernization diagnostics.
var analyzers = append(
	[]*analysis.Analyzer{
		evalglobals.Analyzer,
		installroles.Analyzer,
		nolibpath.Analyzer,
		writableinput.Analyzer,
	},
	fix.Suite...,
)

func main() {
	multichecker.Main(analyzers...)
}
