package license

import (
	"fmt"
	"strings"
	"unicode"
)

// ValidateExpression checks that expr is a syntactically valid SPDX license
// expression with known license and exception identifiers (LicenseRef-*
// identifiers are always accepted).
func ValidateExpression(expr string) error {
	expr = strings.TrimSpace(expr)
	if expr == "" {
		return fmt.Errorf("empty SPDX license expression")
	}
	p := &exprParser{src: expr}
	if err := p.parseExpr(); err != nil {
		return fmt.Errorf("invalid SPDX license expression %q: %w", expr, err)
	}
	p.skipSpace()
	if p.pos != len(p.src) {
		return fmt.Errorf("invalid SPDX license expression %q: unexpected %q", expr, p.src[p.pos:])
	}
	return nil
}

type exprParser struct {
	src string
	pos int
}

func (p *exprParser) skipSpace() {
	for p.pos < len(p.src) && unicode.IsSpace(rune(p.src[p.pos])) {
		p.pos++
	}
}

func (p *exprParser) peekWord() string {
	p.skipSpace()
	start := p.pos
	for p.pos < len(p.src) {
		c := p.src[p.pos]
		if unicode.IsSpace(rune(c)) || c == '(' || c == ')' {
			break
		}
		p.pos++
	}
	return p.src[start:p.pos]
}

func (p *exprParser) parseExpr() error {
	if err := p.parseTerm(); err != nil {
		return err
	}
	for {
		p.skipSpace()
		save := p.pos
		word := p.peekWord()
		if word != "OR" {
			p.pos = save
			return nil
		}
		if err := p.parseTerm(); err != nil {
			return err
		}
	}
}

func (p *exprParser) parseTerm() error {
	if err := p.parseFactor(); err != nil {
		return err
	}
	for {
		p.skipSpace()
		save := p.pos
		word := p.peekWord()
		if word != "AND" {
			p.pos = save
			return nil
		}
		if err := p.parseFactor(); err != nil {
			return err
		}
	}
}

func (p *exprParser) parseFactor() error {
	p.skipSpace()
	if p.pos >= len(p.src) {
		return fmt.Errorf("unexpected end of expression")
	}
	if p.src[p.pos] == '(' {
		p.pos++
		if err := p.parseExpr(); err != nil {
			return err
		}
		p.skipSpace()
		if p.pos >= len(p.src) || p.src[p.pos] != ')' {
			return fmt.Errorf("missing closing parenthesis")
		}
		p.pos++
		return p.parseWith()
	}

	id := p.peekWord()
	if id == "" || id == "AND" || id == "OR" || id == "WITH" {
		return fmt.Errorf("expected license identifier, got %q", id)
	}
	if err := validateLicenseID(id); err != nil {
		return err
	}
	return p.parseWith()
}

func (p *exprParser) parseWith() error {
	p.skipSpace()
	save := p.pos
	word := p.peekWord()
	if word != "WITH" {
		p.pos = save
		return nil
	}
	exc := p.peekWord()
	if exc == "" || exc == "AND" || exc == "OR" || exc == "WITH" {
		return fmt.Errorf("expected exception identifier after WITH, got %q", exc)
	}
	if err := validateExceptionID(exc); err != nil {
		return err
	}
	return nil
}

func validateLicenseID(id string) error {
	if raw, ok := strings.CutSuffix(id, "+"); ok {
		id = raw
		if id == "" {
			return fmt.Errorf("empty license identifier")
		}
	}
	if strings.HasPrefix(id, "LicenseRef-") || strings.HasPrefix(id, "DocumentRef-") {
		if !validRefID(id) {
			return fmt.Errorf("invalid license reference %q", id)
		}
		return nil
	}
	if _, ok := spdxLicenseIDs[id]; !ok {
		return fmt.Errorf("unknown SPDX license identifier %q", id)
	}
	return nil
}

func validateExceptionID(id string) error {
	if strings.HasPrefix(id, "LicenseRef-") || strings.HasPrefix(id, "DocumentRef-") {
		if !validRefID(id) {
			return fmt.Errorf("invalid exception reference %q", id)
		}
		return nil
	}
	if _, ok := spdxExceptionIDs[id]; !ok {
		return fmt.Errorf("unknown SPDX license exception %q", id)
	}
	return nil
}

func validRefID(id string) bool {
	if id == "" {
		return false
	}
	for _, r := range id {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '-' && r != '.' && r != ':' {
			return false
		}
	}
	return true
}

// LicenseListVersion returns the pinned SPDX license list version.
func LicenseListVersion() string { return spdxLicenseListVersion }

// NormalizeExpression collapses whitespace around tokens for deterministic
// output without changing the expression's meaning.
func NormalizeExpression(expr string) string {
	fields := strings.Fields(expr)
	return strings.Join(fields, " ")
}
