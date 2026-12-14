// Package ledger is the domain core of Coin-Go: transactions, parsing of
// free-form user input, money formatting and period summaries.
//
// Money is always held as int64 minor units (cents/kopecks) so that sums
// never suffer from floating point drift.
package ledger

import "time"

// Kind tells whether money went out or came in.
type Kind string

const (
	Expense Kind = "expense"
	Income  Kind = "income"
)

// Transaction is a single recorded movement of money in one chat.
type Transaction struct {
	ID        string
	ChatID    int64
	Kind      Kind
	Amount    int64 // minor units, always positive
	Category  string
	Note      string
	CreatedAt time.Time
}

// Signed returns the amount with a sign: negative for expenses.
func (t Transaction) Signed() int64 {
	if t.Kind == Income {
		return t.Amount
	}
	return -t.Amount
}
