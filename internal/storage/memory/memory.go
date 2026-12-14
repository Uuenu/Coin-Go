// Package memory is an in-process storage.Store. Data is lost on restart;
// it exists for tests and for trying the bot without a database.
package memory

import (
	"context"
	"sort"
	"strconv"
	"sync"
	"time"

	"github.com/Uuenu/Coin-Go/internal/ledger"
	"github.com/Uuenu/Coin-Go/internal/storage"
)

type Store struct {
	mu  sync.RWMutex
	seq int64
	txs map[int64][]ledger.Transaction // per chat, sorted by CreatedAt
}

var _ storage.Store = (*Store)(nil)

func New() *Store {
	return &Store{txs: make(map[int64][]ledger.Transaction)}
}

func (s *Store) Add(_ context.Context, tx *ledger.Transaction) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.seq++
	tx.ID = strconv.FormatInt(s.seq, 10)
	list := append(s.txs[tx.ChatID], *tx)
	sort.SliceStable(list, func(i, j int) bool { return list[i].CreatedAt.Before(list[j].CreatedAt) })
	s.txs[tx.ChatID] = list
	return nil
}

func (s *Store) Get(_ context.Context, chatID int64, id string) (ledger.Transaction, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, tx := range s.txs[chatID] {
		if tx.ID == id {
			return tx, nil
		}
	}
	return ledger.Transaction{}, storage.ErrNotFound
}

func (s *Store) Delete(_ context.Context, chatID int64, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	list := s.txs[chatID]
	for i, tx := range list {
		if tx.ID == id {
			s.txs[chatID] = append(list[:i:i], list[i+1:]...)
			return nil
		}
	}
	return storage.ErrNotFound
}

func (s *Store) Last(_ context.Context, chatID int64) (ledger.Transaction, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	list := s.txs[chatID]
	if len(list) == 0 {
		return ledger.Transaction{}, storage.ErrNotFound
	}
	return list[len(list)-1], nil
}

func (s *Store) Recent(_ context.Context, chatID int64, limit int) ([]ledger.Transaction, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	list := s.txs[chatID]
	out := make([]ledger.Transaction, 0, min(limit, len(list)))
	for i := len(list) - 1; i >= 0 && len(out) < limit; i-- {
		out = append(out, list[i])
	}
	return out, nil
}

func (s *Store) Between(_ context.Context, chatID int64, from, to time.Time) ([]ledger.Transaction, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var out []ledger.Transaction
	for _, tx := range s.txs[chatID] {
		if !from.IsZero() && tx.CreatedAt.Before(from) {
			continue
		}
		if !to.IsZero() && !tx.CreatedAt.Before(to) {
			continue
		}
		out = append(out, tx)
	}
	return out, nil
}

func (s *Store) Close(context.Context) error { return nil }
