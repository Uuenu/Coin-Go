package bot

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/Uuenu/Coin-Go/internal/ledger"
	"github.com/Uuenu/Coin-Go/internal/storage"
	"github.com/Uuenu/Coin-Go/internal/telegram"
)

// Commands is shown in Telegram's "/" menu.
var Commands = []telegram.BotCommand{
	{Command: "today", Description: "Today's spending"},
	{Command: "week", Description: "This week"},
	{Command: "month", Description: "This month"},
	{Command: "balance", Description: "All-time balance"},
	{Command: "history", Description: "Latest entries"},
	{Command: "undo", Description: "Remove the last entry"},
	{Command: "export", Description: "Download everything as CSV"},
	{Command: "help", Description: "How to use Coin-Go"},
}

const (
	defaultHistory = 10
	maxHistory     = 30
)

func (b *Bot) onMessage(ctx context.Context, msg *telegram.Message) error {
	text := strings.TrimSpace(msg.Text)
	if text == "" {
		return nil // stickers, photos, service messages
	}
	chatID := msg.Chat.ID

	if strings.HasPrefix(text, "/") {
		return b.onCommand(ctx, chatID, text)
	}

	entry, err := ledger.Parse(text)
	switch {
	case errors.Is(err, ledger.ErrInvalidAmount):
		return b.send(ctx, chatID, msgBadAmount, nil)
	case err != nil:
		return b.send(ctx, chatID, msgNotUnderstood, nil)
	}
	return b.record(ctx, chatID, entry)
}

func (b *Bot) onCommand(ctx context.Context, chatID int64, text string) error {
	name, arg := splitCommand(text)
	switch name {
	case "start", "help":
		return b.send(ctx, chatID, msgHelp, nil)
	case "today", "day":
		return b.sendReport(ctx, chatID, ledger.Day)
	case "week":
		return b.sendReport(ctx, chatID, ledger.Week)
	case "month":
		return b.sendReport(ctx, chatID, ledger.Month)
	case "balance":
		return b.balance(ctx, chatID)
	case "history":
		return b.history(ctx, chatID, arg)
	case "undo":
		return b.undoLast(ctx, chatID)
	case "export":
		return b.export(ctx, chatID)
	default:
		return b.send(ctx, chatID, msgUnknownCommand, nil)
	}
}

// splitCommand turns "/History@CoinGoBot 20" into ("history", "20").
func splitCommand(text string) (name, arg string) {
	cmd, arg, _ := strings.Cut(text, " ")
	cmd = strings.TrimPrefix(cmd, "/")
	cmd, _, _ = strings.Cut(cmd, "@")
	return strings.ToLower(cmd), strings.TrimSpace(arg)
}

func (b *Bot) record(ctx context.Context, chatID int64, e ledger.Entry) error {
	tx := ledger.Transaction{
		ChatID:    chatID,
		Kind:      e.Kind,
		Amount:    e.Amount,
		Category:  e.Category,
		Note:      e.Note,
		CreatedAt: b.now(),
	}
	if err := b.store.Add(ctx, &tx); err != nil {
		return fmt.Errorf("save: %w", err)
	}

	// The entry is saved; from here on, never report a failure that could
	// make the user send it again and record it twice.
	var today *ledger.Summary
	from, to := ledger.Day.Bounds(b.now().In(b.loc))
	if txs, err := b.store.Between(ctx, chatID, from, to); err == nil {
		s := ledger.Summarize(txs)
		today = &s
	} else {
		b.log.Warn("today's total unavailable", "chat_id", chatID, "err", err)
	}

	b.sendQuietly(ctx, chatID, b.renderSaved(tx, today), savedKeyboard(tx.ID))
	return nil
}

func (b *Bot) reportText(ctx context.Context, chatID int64, p ledger.Period) (string, error) {
	from, to := p.Bounds(b.now().In(b.loc))
	txs, err := b.store.Between(ctx, chatID, from, to)
	if err != nil {
		return "", fmt.Errorf("load %s: %w", p, err)
	}
	return b.renderReport(p, from, to, ledger.Summarize(txs)), nil
}

func (b *Bot) sendReport(ctx context.Context, chatID int64, p ledger.Period) error {
	text, err := b.reportText(ctx, chatID, p)
	if err != nil {
		return err
	}
	return b.send(ctx, chatID, text, reportKeyboard(p))
}

func (b *Bot) balance(ctx context.Context, chatID int64) error {
	txs, err := b.store.Between(ctx, chatID, time.Time{}, time.Time{})
	if err != nil {
		return fmt.Errorf("load all: %w", err)
	}
	return b.send(ctx, chatID, b.renderBalance(txs), nil)
}

func (b *Bot) history(ctx context.Context, chatID int64, arg string) error {
	limit := defaultHistory
	if n, err := strconv.Atoi(arg); err == nil && n > 0 {
		limit = min(n, maxHistory)
	}
	txs, err := b.store.Recent(ctx, chatID, limit)
	if err != nil {
		return fmt.Errorf("load recent: %w", err)
	}
	return b.send(ctx, chatID, b.renderHistory(txs), nil)
}

func (b *Bot) undoLast(ctx context.Context, chatID int64) error {
	tx, err := b.store.Last(ctx, chatID)
	if errors.Is(err, storage.ErrNotFound) {
		return b.send(ctx, chatID, msgNothingToUndo, nil)
	}
	if err != nil {
		return fmt.Errorf("load last: %w", err)
	}
	if err := b.store.Delete(ctx, chatID, tx.ID); err != nil && !errors.Is(err, storage.ErrNotFound) {
		return fmt.Errorf("delete: %w", err)
	}
	return b.send(ctx, chatID, b.renderRemoved(tx), nil)
}

func (b *Bot) export(ctx context.Context, chatID int64) error {
	txs, err := b.store.Between(ctx, chatID, time.Time{}, time.Time{})
	if err != nil {
		return fmt.Errorf("load all: %w", err)
	}
	if len(txs) == 0 {
		return b.send(ctx, chatID, msgNothingToExport, nil)
	}

	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	_ = w.Write([]string{"date", "type", "amount", "category", "note"})
	for _, tx := range txs {
		_ = w.Write([]string{
			tx.CreatedAt.In(b.loc).Format("2006-01-02 15:04:05"),
			string(tx.Kind),
			ledger.DecimalString(tx.Signed()),
			csvSafe(tx.Category),
			csvSafe(tx.Note),
		})
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return fmt.Errorf("write csv: %w", err)
	}

	name := "coin-go-" + b.now().In(b.loc).Format("2006-01-02") + ".csv"
	caption := fmt.Sprintf("%d entries", len(txs))
	return b.api.SendDocument(ctx, chatID, name, buf.Bytes(), caption)
}

// csvSafe stops spreadsheet apps from treating user text as a formula.
func csvSafe(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}

// Inline buttons. Callback data is "<action>:<argument>".
const (
	cbUndo   = "undo"   // undo:<transaction id>  removes that entry
	cbReport = "report" // report:<period>        switches a report in place
	cbShow   = "show"   // show:<period>          sends a new report
)

func (b *Bot) onCallback(ctx context.Context, q *telegram.CallbackQuery) error {
	if q.Message == nil {
		b.answer(ctx, q.ID, "")
		return nil
	}
	chatID, msgID := q.Message.Chat.ID, q.Message.MessageID
	action, arg, _ := strings.Cut(q.Data, ":")

	switch action {
	case cbUndo:
		tx, err := b.store.Get(ctx, chatID, arg)
		if errors.Is(err, storage.ErrNotFound) {
			b.answer(ctx, q.ID, "Already removed")
			return nil
		}
		if err != nil {
			b.answer(ctx, q.ID, "Something went wrong, try again")
			return err
		}
		if err := b.store.Delete(ctx, chatID, tx.ID); err != nil && !errors.Is(err, storage.ErrNotFound) {
			b.answer(ctx, q.ID, "Something went wrong, try again")
			return err
		}
		b.answer(ctx, q.ID, "Removed")
		return ignoreNotModified(b.api.EditMessageText(ctx, chatID, msgID, b.renderRemoved(tx), nil))

	case cbReport, cbShow:
		p, ok := ledger.ParsePeriod(arg)
		if !ok {
			b.answer(ctx, q.ID, "")
			return nil
		}
		text, err := b.reportText(ctx, chatID, p)
		if err != nil {
			b.answer(ctx, q.ID, "Something went wrong, try again")
			return err
		}
		b.answer(ctx, q.ID, "")
		if action == cbShow {
			return b.send(ctx, chatID, text, reportKeyboard(p))
		}
		return ignoreNotModified(b.api.EditMessageText(ctx, chatID, msgID, text, reportKeyboard(p)))

	default:
		b.answer(ctx, q.ID, "")
		return nil
	}
}

func savedKeyboard(txID string) *telegram.InlineKeyboardMarkup {
	return &telegram.InlineKeyboardMarkup{InlineKeyboard: [][]telegram.InlineKeyboardButton{{
		{Text: "↩️ Undo", CallbackData: cbUndo + ":" + txID},
		{Text: "📊 Today", CallbackData: cbShow + ":" + string(ledger.Day)},
	}}}
}

func reportKeyboard(current ledger.Period) *telegram.InlineKeyboardMarkup {
	btn := func(p ledger.Period, label string) telegram.InlineKeyboardButton {
		if p == current {
			label = "· " + label + " ·"
		}
		return telegram.InlineKeyboardButton{Text: label, CallbackData: cbReport + ":" + string(p)}
	}
	return &telegram.InlineKeyboardMarkup{InlineKeyboard: [][]telegram.InlineKeyboardButton{{
		btn(ledger.Day, "Today"), btn(ledger.Week, "Week"), btn(ledger.Month, "Month"),
	}}}
}

func (b *Bot) send(ctx context.Context, chatID int64, text string, markup *telegram.InlineKeyboardMarkup) error {
	_, err := b.api.SendMessage(ctx, chatID, text, markup)
	return err
}

// sendQuietly is for replies whose failure must not trigger another reply.
func (b *Bot) sendQuietly(ctx context.Context, chatID int64, text string, markup *telegram.InlineKeyboardMarkup) {
	if err := b.send(ctx, chatID, text, markup); err != nil {
		b.log.Error("send failed", "chat_id", chatID, "err", err)
	}
}

func (b *Bot) answer(ctx context.Context, callbackID, text string) {
	if err := b.api.AnswerCallbackQuery(ctx, callbackID, text); err != nil {
		b.log.Debug("answer callback failed", "err", err)
	}
}

func ignoreNotModified(err error) error {
	if telegram.IsNotModified(err) {
		return nil
	}
	return err
}
