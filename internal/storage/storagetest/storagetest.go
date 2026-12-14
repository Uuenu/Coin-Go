// Package storagetest is a contract test suite every storage.Store
// implementation must pass.
package storagetest

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Uuenu/Coin-Go/internal/ledger"
	"github.com/Uuenu/Coin-Go/internal/storage"
)

// Run exercises s. It expects s to start empty.
func Run(t *testing.T, s storage.Store) {
	t.Helper()
	ctx := context.Background()
	base := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)

	add := func(chat, amount int64, at time.Time) ledger.Transaction {
		t.Helper()
		tx := ledger.Transaction{ChatID: chat, Kind: ledger.Expense, Amount: amount, Category: "x", Note: "n", CreatedAt: at}
		if err := s.Add(ctx, &tx); err != nil {
			t.Fatal(err)
		}
		if tx.ID == "" {
			t.Fatal("Add did not set an ID")
		}
		return tx
	}

	a := add(1, 100, base)
	b := add(1, 200, base.Add(2*time.Hour))
	add(1, 150, base.Add(time.Hour)) // inserted out of order on purpose
	add(2, 999, base)

	got, err := s.Get(ctx, 1, a.ID)
	if err != nil || got.Amount != 100 || got.Note != "n" || got.Kind != ledger.Expense || !got.CreatedAt.Equal(base) {
		t.Fatalf("Get = %+v, %v", got, err)
	}
	if last, err := s.Last(ctx, 1); err != nil || last.ID != b.ID {
		t.Fatalf("Last = %+v, %v; want %s", last, err, b.ID)
	}

	recent, err := s.Recent(ctx, 1, 2)
	if err != nil || len(recent) != 2 || recent[0].Amount != 200 || recent[1].Amount != 150 {
		t.Fatalf("Recent = %+v, %v", recent, err)
	}

	between, err := s.Between(ctx, 1, base, base.Add(2*time.Hour))
	if err != nil || len(between) != 2 || between[0].Amount != 100 || between[1].Amount != 150 {
		t.Fatalf("Between [from, to) = %+v, %v", between, err)
	}
	if all, _ := s.Between(ctx, 1, time.Time{}, time.Time{}); len(all) != 3 {
		t.Fatalf("Between unbounded = %d entries, want 3", len(all))
	}
	if since, _ := s.Between(ctx, 1, base.Add(time.Hour), time.Time{}); len(since) != 2 {
		t.Fatalf("Between open end = %d entries, want 2", len(since))
	}

	// Chats are isolated.
	if _, err := s.Get(ctx, 2, a.ID); !errors.Is(err, storage.ErrNotFound) {
		t.Fatalf("cross-chat Get: %v", err)
	}
	if err := s.Delete(ctx, 2, a.ID); !errors.Is(err, storage.ErrNotFound) {
		t.Fatalf("cross-chat Delete: %v", err)
	}

	if err := s.Delete(ctx, 1, a.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete(ctx, 1, a.ID); !errors.Is(err, storage.ErrNotFound) {
		t.Fatalf("second Delete: %v", err)
	}
	if _, err := s.Get(ctx, 1, "not-an-id"); !errors.Is(err, storage.ErrNotFound) {
		t.Fatalf("Get with garbage ID: %v", err)
	}
	if _, err := s.Last(ctx, 3); !errors.Is(err, storage.ErrNotFound) {
		t.Fatalf("Last on empty chat: %v", err)
	}
	if empty, err := s.Recent(ctx, 3, 5); err != nil || len(empty) != 0 {
		t.Fatalf("Recent on empty chat = %+v, %v", empty, err)
	}
}
