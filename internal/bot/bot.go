// Package bot turns Telegram updates into ledger operations and replies.
package bot

import (
	"context"
	"errors"
	"log/slog"
	"runtime/debug"
	"time"

	"github.com/Uuenu/Coin-Go/internal/storage"
	"github.com/Uuenu/Coin-Go/internal/telegram"
)

// API is the subset of the Telegram client the bot needs to reply.
type API interface {
	SendMessage(ctx context.Context, chatID int64, text string, markup *telegram.InlineKeyboardMarkup) (telegram.Message, error)
	EditMessageText(ctx context.Context, chatID, messageID int64, text string, markup *telegram.InlineKeyboardMarkup) error
	AnswerCallbackQuery(ctx context.Context, callbackID, text string) error
	SendDocument(ctx context.Context, chatID int64, filename string, data []byte, caption string) error
}

// Updater is a source of updates (long polling).
type Updater interface {
	GetUpdates(ctx context.Context, offset int64, timeout int) ([]telegram.Update, error)
}

type Options struct {
	// Location is used for "today", "this week" and displayed times.
	Location *time.Location
	// Currency is appended to amounts, e.g. "₽" or "USD". Optional.
	Currency string
	Logger   *slog.Logger
	// Now is the clock; tests replace it.
	Now func() time.Time
}

type Bot struct {
	api      API
	store    storage.Store
	loc      *time.Location
	currency string
	log      *slog.Logger
	now      func() time.Time
}

func New(api API, store storage.Store, opts Options) *Bot {
	b := &Bot{
		api:      api,
		store:    store,
		loc:      opts.Location,
		currency: opts.Currency,
		log:      opts.Logger,
		now:      opts.Now,
	}
	if b.loc == nil {
		b.loc = time.UTC
	}
	if b.log == nil {
		b.log = slog.Default()
	}
	if b.now == nil {
		b.now = time.Now
	}
	return b
}

const (
	pollTimeout   = 30 // seconds Telegram holds a getUpdates request open
	handleTimeout = 20 * time.Second
	minBackoff    = time.Second
	maxBackoff    = 30 * time.Second
)

// Run long-polls for updates until ctx is cancelled. It returns nil on a
// clean shutdown and an error only when continuing makes no sense (for
// example, the token was revoked). Transient failures are retried with
// exponential backoff.
func (b *Bot) Run(ctx context.Context, u Updater) error {
	var offset int64
	backoff := minBackoff
	for ctx.Err() == nil {
		updates, err := u.GetUpdates(ctx, offset, pollTimeout)
		if err != nil {
			if ctx.Err() != nil {
				break
			}
			if telegram.IsUnauthorized(err) {
				return err
			}
			wait := backoff
			var apiErr *telegram.APIError
			if errors.As(err, &apiErr) && apiErr.RetryAfter > 0 {
				wait = apiErr.RetryAfter
			}
			b.log.Warn("polling failed", "err", err, "retry_in", wait)
			if !sleep(ctx, wait) {
				break
			}
			backoff = min(backoff*2, maxBackoff)
			continue
		}
		backoff = minBackoff

		for _, upd := range updates {
			// Let an update that is already being handled finish even if a
			// shutdown signal arrives mid-way.
			hctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), handleTimeout)
			b.Handle(hctx, upd)
			cancel()
			offset = upd.UpdateID + 1
		}
	}
	b.log.Info("polling stopped")
	return nil
}

// Handle processes one update. It never panics and never returns an
// error: failures are logged and, where possible, reported to the user.
func (b *Bot) Handle(ctx context.Context, upd telegram.Update) {
	defer func() {
		if r := recover(); r != nil {
			b.log.Error("panic while handling update", "update_id", upd.UpdateID, "panic", r, "stack", string(debug.Stack()))
		}
	}()

	switch {
	case upd.Message != nil:
		if err := b.onMessage(ctx, upd.Message); err != nil {
			b.log.Error("message failed", "update_id", upd.UpdateID, "chat_id", upd.Message.Chat.ID, "err", err)
			b.sendQuietly(ctx, upd.Message.Chat.ID, msgOops, nil)
		}
	case upd.CallbackQuery != nil:
		if err := b.onCallback(ctx, upd.CallbackQuery); err != nil {
			b.log.Error("button failed", "update_id", upd.UpdateID, "data", upd.CallbackQuery.Data, "err", err)
		}
	}
}

func sleep(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}
