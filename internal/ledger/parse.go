package ledger

import (
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"
)

var (
	// ErrNotEntry means the text does not look like a transaction at all.
	ErrNotEntry = errors.New("ledger: text is not a transaction")
	// ErrInvalidAmount means the text starts like an amount but is malformed,
	// zero, too precise or too large.
	ErrInvalidAmount = errors.New("ledger: invalid amount")
)

const (
	// DefaultCategory is used when the user gives only an amount.
	DefaultCategory = "other"
	// MaxAmount caps a single entry at one billion units.
	MaxAmount int64 = 1_000_000_000_00

	maxCategoryLen = 32
	maxNoteLen     = 200
)

// Entry is a parsed, not yet stored, transaction.
type Entry struct {
	Kind     Kind
	Amount   int64
	Category string
	Note     string
}

// Parse turns a chat message into an Entry.
//
//	250                 expense of 250 in "other"
//	250 coffee          expense of 250 in "coffee"
//	12,99 books Dune    expense of 12.99 in "books", note "Dune"
//	1.5k rent           expense of 1500 in "rent"
//	+50000 salary       income of 50000 in "salary"
//
// The first word after the amount is the category, the rest is a note.
func Parse(text string) (Entry, error) {
	fields := strings.Fields(text)
	if len(fields) == 0 {
		return Entry{}, ErrNotEntry
	}

	kind := Expense
	tok, rest := fields[0], fields[1:]
	switch {
	case strings.HasPrefix(tok, "+"):
		kind, tok = Income, tok[1:]
	case strings.HasPrefix(tok, "-"):
		tok = tok[1:]
	case strings.HasPrefix(tok, "−"): // U+2212, what phones often autocorrect to
		tok = strings.TrimPrefix(tok, "−")
	}
	if tok == "" && len(rest) > 0 { // "+ 500 salary"
		tok, rest = rest[0], rest[1:]
	}

	amount, err := parseAmount(tok)
	if err != nil {
		return Entry{}, err
	}

	e := Entry{Kind: kind, Amount: amount, Category: DefaultCategory}
	if len(rest) > 0 {
		if c := normalizeCategory(rest[0]); c != "" {
			e.Category = c
			rest = rest[1:]
		}
		e.Note = truncate(strings.Join(rest, " "), maxNoteLen)
	}
	return e, nil
}

// parseAmount converts "250", "12.5", "12,50", "1.5k" into minor units.
func parseAmount(s string) (int64, error) {
	if s == "" || s[0] < '0' || s[0] > '9' {
		return 0, ErrNotEntry
	}

	exp := 2 // minor units per unit = 10^2
	lower := strings.ToLower(s)
	switch {
	case strings.HasSuffix(lower, "k"):
		s, exp = s[:len(s)-len("k")], exp+3
	case strings.HasSuffix(lower, "к"): // Cyrillic "к" (тысяча)
		s, exp = s[:len(s)-len("к")], exp+3
	}

	s = strings.ReplaceAll(s, ",", ".")
	intPart, frac, _ := strings.Cut(s, ".")
	if !allDigits(intPart) || !allDigits(frac) || intPart == "" {
		return 0, ErrInvalidAmount
	}
	if len(frac) > exp {
		return 0, ErrInvalidAmount // more precise than a cent
	}

	digits := strings.TrimLeft(intPart+frac, "0")
	zeros := exp - len(frac)
	if len(digits)+zeros > 15 {
		return 0, ErrInvalidAmount // would overflow long before MaxAmount matters
	}

	var v int64
	for _, d := range digits {
		v = v*10 + int64(d-'0')
	}
	for range zeros {
		v *= 10
	}
	if v <= 0 || v > MaxAmount {
		return 0, ErrInvalidAmount
	}
	return v, nil
}

func allDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func normalizeCategory(s string) string {
	s = strings.TrimFunc(s, unicode.IsPunct)
	return truncate(strings.ToLower(s), maxCategoryLen)
}

func truncate(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	r := []rune(s)
	return string(r[:n-1]) + "…"
}
