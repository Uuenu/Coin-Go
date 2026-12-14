// Package storage defines how transactions are persisted.
package storage

import (
	"context"
	"errors"
	"time"

	"github.com/Uuenu/Coin-Go/internal/ledger"
)

// ErrNotFound is returned when the requested transaction does not exist
// in the given chat.
var ErrNotFound = errors.New("storage: not found")

// Store persists transactions. Every lookup is scoped to a chat, so one
// chat can never read or delete another chat's data.
type Store interface {
	// Add stores tx and fills in tx.ID.
	Add(ctx context.Context, tx *ledger.Transaction) error
	Get(ctx context.Context, chatID int64, id string) (ledger.Transaction, error)
	Delete(ctx context.Context, chatID int64, id string) error
	// Last returns the most recently created transaction.
	Last(ctx context.Context, chatID int64) (ledger.Transaction, error)
	// Recent returns up to limit transactions, newest first.
	Recent(ctx context.Context, chatID int64, limit int) ([]ledger.Transaction, error)
	// Between returns transactions created in [from, to), oldest first.
	// A zero from or to leaves that side unbounded.
	Between(ctx context.Context, chatID int64, from, to time.Time) ([]ledger.Transaction, error)
	Close(ctx context.Context) error
}
