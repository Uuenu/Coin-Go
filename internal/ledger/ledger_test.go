package ledger

import (
	"errors"
	"testing"
	"time"
)

func TestParse(t *testing.T) {
	tests := []struct {
		in   string
		want Entry
		err  error
	}{
		{"250", Entry{Expense, 25000, "other", ""}, nil},
		{"250 coffee", Entry{Expense, 25000, "coffee", ""}, nil},
		{"  250   Coffee   oat latte ", Entry{Expense, 25000, "coffee", "oat latte"}, nil},
		{"12,99 books Dune", Entry{Expense, 1299, "books", "Dune"}, nil},
		{"12.5 #Food", Entry{Expense, 1250, "food", ""}, nil},
		{"1.5k rent April", Entry{Expense, 150000, "rent", "April"}, nil},
		{"2К продукты", Entry{Expense, 200000, "продукты", ""}, nil},
		{"+50000 salary", Entry{Income, 5000000, "salary", ""}, nil},
		{"+ 100 gift from mom", Entry{Income, 10000, "gift", "from mom"}, nil},
		{"-300 taxi", Entry{Expense, 30000, "taxi", ""}, nil},
		{"−300 taxi", Entry{Expense, 30000, "taxi", ""}, nil},
		{"0.01", Entry{Expense, 1, "other", ""}, nil},
		{"100 — dinner", Entry{Expense, 10000, "other", "— dinner"}, nil},

		{"", Entry{}, ErrNotEntry},
		{"hello", Entry{}, ErrNotEntry},
		{"coffee 250", Entry{}, ErrNotEntry},
		{"+", Entry{}, ErrNotEntry},
		{".5", Entry{}, ErrNotEntry},
		{"0", Entry{}, ErrInvalidAmount},
		{"1.234", Entry{}, ErrInvalidAmount},
		{"1.2.3", Entry{}, ErrInvalidAmount},
		{"2nd", Entry{}, ErrInvalidAmount},
		{"99999999999999999999", Entry{}, ErrInvalidAmount},
		{"1000000001", Entry{}, ErrInvalidAmount},
	}
	for _, tt := range tests {
		got, err := Parse(tt.in)
		if !errors.Is(err, tt.err) {
			t.Errorf("Parse(%q) error = %v, want %v", tt.in, err, tt.err)
			continue
		}
		if got != tt.want {
			t.Errorf("Parse(%q) = %+v, want %+v", tt.in, got, tt.want)
		}
	}
}

func TestFormat(t *testing.T) {
	tests := []struct {
		in             int64
		human, decimal string
	}{
		{0, "0", "0.00"},
		{25000, "250", "250.00"},
		{1250, "12.50", "12.50"},
		{123456789, "1 234 567.89", "1234567.89"},
		{-100000, "−1 000", "-1000.00"},
	}
	for _, tt := range tests {
		if got := FormatAmount(tt.in); got != tt.human {
			t.Errorf("FormatAmount(%d) = %q, want %q", tt.in, got, tt.human)
		}
		if got := DecimalString(tt.in); got != tt.decimal {
			t.Errorf("DecimalString(%d) = %q, want %q", tt.in, got, tt.decimal)
		}
	}
	if got := FormatSigned(500); got != "+5" {
		t.Errorf("FormatSigned(500) = %q", got)
	}
}

func TestBounds(t *testing.T) {
	loc := time.FixedZone("MSK", 3*3600)
	now := time.Date(2026, 12, 17, 15, 30, 0, 0, loc) // Thursday
	tests := []struct {
		p        Period
		from, to time.Time
	}{
		{Day, time.Date(2026, 12, 17, 0, 0, 0, 0, loc), time.Date(2026, 12, 18, 0, 0, 0, 0, loc)},
		{Week, time.Date(2026, 12, 14, 0, 0, 0, 0, loc), time.Date(2026, 12, 21, 0, 0, 0, 0, loc)},
		{Month, time.Date(2026, 12, 1, 0, 0, 0, 0, loc), time.Date(2027, 1, 1, 0, 0, 0, 0, loc)},
	}
	for _, tt := range tests {
		from, to := tt.p.Bounds(now)
		if !from.Equal(tt.from) || !to.Equal(tt.to) {
			t.Errorf("%s bounds = [%v, %v), want [%v, %v)", tt.p, from, to, tt.from, tt.to)
		}
	}

	sunday := time.Date(2026, 12, 20, 23, 0, 0, 0, loc)
	if from, _ := Week.Bounds(sunday); from.Day() != 14 {
		t.Errorf("week of Sunday should start Monday 14th, got %v", from)
	}
}

func TestSummarize(t *testing.T) {
	s := Summarize([]Transaction{
		{Kind: Expense, Amount: 300, Category: "food"},
		{Kind: Expense, Amount: 500, Category: "taxi"},
		{Kind: Expense, Amount: 400, Category: "food"},
		{Kind: Income, Amount: 10000, Category: "salary"},
	})
	if s.Expense != 1200 || s.Income != 10000 || s.Net() != 8800 || s.Count != 4 {
		t.Fatalf("unexpected totals: %+v", s)
	}
	if len(s.Spending) != 2 || s.Spending[0] != (CategoryTotal{"food", 700, 2}) {
		t.Fatalf("unexpected spending: %+v", s.Spending)
	}
	if len(s.Earnings) != 1 || s.Earnings[0].Name != "salary" {
		t.Fatalf("unexpected earnings: %+v", s.Earnings)
	}
}
