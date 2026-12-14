package ledger

import (
	"sort"
	"time"
)

// Period is a reporting window anchored at "now".
type Period string

const (
	Day   Period = "day"
	Week  Period = "week"
	Month Period = "month"
)

// ParsePeriod accepts "day", "week" or "month".
func ParsePeriod(s string) (Period, bool) {
	switch p := Period(s); p {
	case Day, Week, Month:
		return p, true
	}
	return "", false
}

// Bounds returns the half-open interval [from, to) of the period that
// contains now, in now's location. Weeks start on Monday.
func (p Period) Bounds(now time.Time) (from, to time.Time) {
	y, m, d := now.Date()
	loc := now.Location()
	switch p {
	case Week:
		start := time.Date(y, m, d, 0, 0, 0, 0, loc)
		start = start.AddDate(0, 0, -((int(start.Weekday()) + 6) % 7))
		return start, start.AddDate(0, 0, 7)
	case Month:
		start := time.Date(y, m, 1, 0, 0, 0, 0, loc)
		return start, start.AddDate(0, 1, 0)
	default:
		start := time.Date(y, m, d, 0, 0, 0, 0, loc)
		return start, start.AddDate(0, 0, 1)
	}
}

// CategoryTotal is the sum of one category.
type CategoryTotal struct {
	Name   string
	Amount int64
	Count  int
}

// Summary aggregates a set of transactions.
type Summary struct {
	Income   int64
	Expense  int64
	Count    int
	Spending []CategoryTotal // largest first
	Earnings []CategoryTotal // largest first
}

// Net is income minus expenses.
func (s Summary) Net() int64 { return s.Income - s.Expense }

// Summarize totals transactions overall and per category.
func Summarize(txs []Transaction) Summary {
	var s Summary
	spend := map[string]*CategoryTotal{}
	earn := map[string]*CategoryTotal{}
	for _, tx := range txs {
		s.Count++
		bucket := spend
		if tx.Kind == Income {
			s.Income += tx.Amount
			bucket = earn
		} else {
			s.Expense += tx.Amount
		}
		ct, ok := bucket[tx.Category]
		if !ok {
			ct = &CategoryTotal{Name: tx.Category}
			bucket[tx.Category] = ct
		}
		ct.Amount += tx.Amount
		ct.Count++
	}
	s.Spending = sortedTotals(spend)
	s.Earnings = sortedTotals(earn)
	return s
}

func sortedTotals(m map[string]*CategoryTotal) []CategoryTotal {
	out := make([]CategoryTotal, 0, len(m))
	for _, ct := range m {
		out = append(out, *ct)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Amount != out[j].Amount {
			return out[i].Amount > out[j].Amount
		}
		return out[i].Name < out[j].Name
	})
	return out
}
