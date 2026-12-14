package bot

import (
	"context"
	"encoding/csv"
	"errors"
	"io"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Uuenu/Coin-Go/internal/storage/memory"
	"github.com/Uuenu/Coin-Go/internal/telegram"
)

const chat = 100

type sent struct {
	chatID, msgID int64
	text          string
	markup        *telegram.InlineKeyboardMarkup
	edit          bool
}

type fakeAPI struct {
	mu       sync.Mutex
	messages []sent
	answers  []string
	docs     map[string][]byte
	nextID   int64
}

func (f *fakeAPI) SendMessage(_ context.Context, chatID int64, text string, m *telegram.InlineKeyboardMarkup) (telegram.Message, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.nextID++
	f.messages = append(f.messages, sent{chatID: chatID, msgID: f.nextID, text: text, markup: m})
	return telegram.Message{MessageID: f.nextID, Chat: telegram.Chat{ID: chatID}}, nil
}

func (f *fakeAPI) EditMessageText(_ context.Context, chatID, msgID int64, text string, m *telegram.InlineKeyboardMarkup) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.messages = append(f.messages, sent{chatID: chatID, msgID: msgID, text: text, markup: m, edit: true})
	return nil
}

func (f *fakeAPI) AnswerCallbackQuery(_ context.Context, _ string, text string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.answers = append(f.answers, text)
	return nil
}

func (f *fakeAPI) SendDocument(_ context.Context, _ int64, name string, data []byte, _ string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.docs == nil {
		f.docs = map[string][]byte{}
	}
	f.docs[name] = data
	return nil
}

func (f *fakeAPI) last(t *testing.T) sent {
	t.Helper()
	if len(f.messages) == 0 {
		t.Fatal("bot sent nothing")
	}
	return f.messages[len(f.messages)-1]
}

type harness struct {
	t     *testing.T
	bot   *Bot
	api   *fakeAPI
	store *memory.Store
	now   time.Time
}

func newHarness(t *testing.T) *harness {
	h := &harness{
		t:     t,
		api:   &fakeAPI{},
		store: memory.New(),
		now:   time.Date(2026, 12, 14, 9, 30, 0, 0, time.UTC), // Monday
	}
	h.bot = New(h.api, h.store, Options{
		Currency: "₽",
		Logger:   slog.New(slog.NewTextHandler(io.Discard, nil)),
		Now:      func() time.Time { return h.now },
	})
	return h
}

func (h *harness) say(text string) sent {
	h.bot.Handle(context.Background(), telegram.Update{Message: &telegram.Message{
		Chat: telegram.Chat{ID: chat}, Text: text,
	}})
	return h.api.last(h.t)
}

func (h *harness) tap(msgID int64, data string) {
	h.bot.Handle(context.Background(), telegram.Update{CallbackQuery: &telegram.CallbackQuery{
		ID: "cb", Data: data,
		Message: &telegram.Message{MessageID: msgID, Chat: telegram.Chat{ID: chat}},
	}})
}

func mustContain(t *testing.T, text string, parts ...string) {
	t.Helper()
	for _, p := range parts {
		if !strings.Contains(text, p) {
			t.Errorf("expected %q in:\n%s", p, text)
		}
	}
}

func TestRecordAndReport(t *testing.T) {
	h := newHarness(t)

	reply := h.say("250 coffee oat latte")
	mustContain(t, reply.text, "Spent <b>250 ₽</b> · coffee", "<i>oat latte</i>", "Spent today: <b>250 ₽</b>")
	if reply.markup == nil || !strings.HasPrefix(reply.markup.InlineKeyboard[0][0].CallbackData, "undo:") {
		t.Fatalf("expected an undo button, got %+v", reply.markup)
	}

	h.say("750 food")
	h.say("+10000 salary")
	h.now = h.now.AddDate(0, 0, -3) // last week
	h.say("999 old")
	h.now = h.now.AddDate(0, 0, 3)

	today := h.say("/today")
	mustContain(t, today.text, "<b>Today</b>", "Spent: <b>1 000 ₽</b>", "Earned: <b>10 000 ₽</b>",
		"Net: <b>+9 000 ₽</b>", "food", "75%", "coffee", "25%", "3 entries")
	if strings.Contains(today.text, "old") {
		t.Errorf("today's report includes last week's entry:\n%s", today.text)
	}

	month := h.say("/month@CoinGoBot")
	mustContain(t, month.text, "December 2026", "4 entries", "old")
}

func TestUndoButton(t *testing.T) {
	h := newHarness(t)
	saved := h.say("300 taxi")
	undo := saved.markup.InlineKeyboard[0][0].CallbackData

	h.tap(saved.msgID, undo)
	edit := h.api.last(t)
	if !edit.edit || edit.msgID != saved.msgID {
		t.Fatalf("expected the saved message to be edited, got %+v", edit)
	}
	mustContain(t, edit.text, "Removed", "taxi")
	if all, _ := h.store.Between(context.Background(), chat, time.Time{}, time.Time{}); len(all) != 0 {
		t.Fatalf("entry still stored: %+v", all)
	}

	h.tap(saved.msgID, undo) // double tap
	if got := h.api.answers[len(h.api.answers)-1]; got != "Already removed" {
		t.Fatalf("second tap answered %q", got)
	}
}

func TestUndoCommand(t *testing.T) {
	h := newHarness(t)
	mustContain(t, h.say("/undo").text, "Nothing to undo")
	h.say("100 a")
	h.now = h.now.Add(time.Minute)
	h.say("200 b")
	mustContain(t, h.say("/undo").text, "Removed", "b")
	mustContain(t, h.say("/history").text, "Latest 1 entry", "a")
}

func TestReportSwitchEditsInPlace(t *testing.T) {
	h := newHarness(t)
	h.say("100 a")
	report := h.say("/today")
	h.tap(report.msgID, "report:week")
	edit := h.api.last(t)
	if !edit.edit || edit.msgID != report.msgID {
		t.Fatalf("expected in-place edit, got %+v", edit)
	}
	mustContain(t, edit.text, "This week", "14 – 20 Dec")
}

func TestFriendlyErrors(t *testing.T) {
	h := newHarness(t)
	mustContain(t, h.say("hello").text, "didn't catch that")
	mustContain(t, h.say("1.234 x").text, "doesn't look right")
	mustContain(t, h.say("/nope").text, "don't know that command")
	mustContain(t, h.say("/start").text, "Coin-Go", "+50000 salary")
	mustContain(t, h.say("/today").text, "Nothing recorded yet")
}

func TestUserTextIsEscaped(t *testing.T) {
	h := newHarness(t)
	reply := h.say("5 <b>x</b> <script>")
	if strings.Contains(reply.text, "<script>") || strings.Contains(reply.text, "<b>x</b>") {
		t.Fatalf("unescaped user input:\n%s", reply.text)
	}
}

func TestExport(t *testing.T) {
	h := newHarness(t)
	mustContain(t, h.say("/export").text, "Nothing to export")
	h.say("12.50 books =HYPERLINK(evil)")
	h.say("+100 gift")
	h.bot.Handle(context.Background(), telegram.Update{Message: &telegram.Message{Chat: telegram.Chat{ID: chat}, Text: "/export"}})

	data := h.api.docs["coin-go-2026-12-14.csv"]
	rows, err := csv.NewReader(strings.NewReader(string(data))).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 3 || rows[1][2] != "-12.50" || rows[2][2] != "100.00" || rows[1][4] != "'=HYPERLINK(evil)" {
		t.Fatalf("unexpected csv: %q", rows)
	}
}

func TestChatsAreIsolated(t *testing.T) {
	h := newHarness(t)
	saved := h.say("300 taxi")
	undo := saved.markup.InlineKeyboard[0][0].CallbackData

	// Someone forwards the button data from another chat.
	h.bot.Handle(context.Background(), telegram.Update{CallbackQuery: &telegram.CallbackQuery{
		ID: "cb", Data: undo, Message: &telegram.Message{MessageID: 1, Chat: telegram.Chat{ID: 999}},
	}})
	if all, _ := h.store.Between(context.Background(), chat, time.Time{}, time.Time{}); len(all) != 1 {
		t.Fatal("another chat removed this chat's entry")
	}
}

type scriptedUpdater struct {
	calls   int
	updates [][]telegram.Update
	cancel  context.CancelFunc
	offsets []int64
}

func (s *scriptedUpdater) GetUpdates(_ context.Context, offset int64, _ int) ([]telegram.Update, error) {
	s.offsets = append(s.offsets, offset)
	s.calls++
	if s.calls > len(s.updates) {
		s.cancel()
		return nil, context.Canceled
	}
	return s.updates[s.calls-1], nil
}

func TestRunAdvancesOffset(t *testing.T) {
	h := newHarness(t)
	ctx, cancel := context.WithCancel(context.Background())
	u := &scriptedUpdater{cancel: cancel, updates: [][]telegram.Update{
		{{UpdateID: 5, Message: &telegram.Message{Chat: telegram.Chat{ID: chat}, Text: "1 a"}}},
		{{UpdateID: 6, Message: &telegram.Message{Chat: telegram.Chat{ID: chat}, Text: "2 b"}}},
	}}
	if err := h.bot.Run(ctx, u); err != nil {
		t.Fatal(err)
	}
	if want := []int64{0, 6, 7}; len(u.offsets) != 3 || u.offsets[1] != want[1] || u.offsets[2] != want[2] {
		t.Fatalf("offsets = %v, want %v", u.offsets, want)
	}
	if all, _ := h.store.Between(ctx, chat, time.Time{}, time.Time{}); len(all) != 2 {
		t.Fatalf("stored %d entries, want 2", len(all))
	}
}

type deadUpdater struct{}

func (deadUpdater) GetUpdates(context.Context, int64, int) ([]telegram.Update, error) {
	return nil, &telegram.APIError{Method: "getUpdates", Code: 401, Description: "Unauthorized"}
}

func TestRunStopsOnBadToken(t *testing.T) {
	err := newHarness(t).bot.Run(context.Background(), deadUpdater{})
	if !telegram.IsUnauthorized(err) {
		t.Fatalf("expected unauthorized error, got %v", err)
	}
	var apiErr *telegram.APIError
	if !errors.As(err, &apiErr) {
		t.Fatal("expected APIError")
	}
}
