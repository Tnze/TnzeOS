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

	"github.com/Tnze/TnzeOS/vet/evalglobals"
	"github.com/Tnze/TnzeOS/vet/installroles"
	"github.com/Tnze/TnzeOS/vet/nolibpath"
	"github.com/Tnze/TnzeOS/vet/writableinput"
)

// analyzers is the list of custom checks run by this tool. New rules are
// added as their own package under vet/ and registered here.
var analyzers = []*analysis.Analyzer{
	evalglobals.Analyzer,
	installroles.Analyzer,
	nolibpath.Analyzer,
	writableinput.Analyzer,
}

func main() {
	multichecker.Main(analyzers...)
}
