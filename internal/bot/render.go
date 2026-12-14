package bot

import (
	"fmt"
	"html"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Uuenu/Coin-Go/internal/ledger"
)

// All texts use Telegram's HTML parse mode. Anything that came from a
// user must go through html.EscapeString.

const msgHelp = `👋 <b>Coin-Go</b> keeps track of your money right here in the chat.

<b>Spent something?</b> Just send the amount:
<code>250 coffee</code>
<code>12,99 books Dune</code>
<code>1.5k rent December</code>

<b>Got paid?</b> Start with a plus:
<code>+50000 salary</code>

The first word after the amount is the <b>category</b>, the rest is a <b>note</b>.

<b>Reports</b>
/today · /week · /month — where the money went
/balance — everything since day one
/history — latest entries (/history 20 for more)

<b>Fixing mistakes</b>
Tap <b>↩️ Undo</b> under an entry, or send /undo.

/export — download all entries as a CSV file`

const (
	msgNotUnderstood   = "🤔 I didn't catch that. Send an amount like <code>250 coffee</code>, or /help."
	msgBadAmount       = "🔢 That amount doesn't look right. Try <code>250</code>, <code>12.50</code> or <code>1.5k</code>."
	msgUnknownCommand  = "🤷 I don't know that command. See /help."
	msgNothingToUndo   = "Nothing to undo — there are no entries yet."
	msgNothingToExport = "Nothing to export yet. Send <code>250 coffee</code> to add your first entry."
	msgOops            = "⚠️ Something went wrong on my side. Please try again in a moment."
)

const (
	topCategories = 8
	barWidth      = 10
	maxNameWidth  = 12
)

func (b *Bot) money(minor int64) string {
	s := ledger.FormatAmount(minor)
	if b.currency != "" {
		s += " " + html.EscapeString(b.currency)
	}
	return s
}

func (b *Bot) signedMoney(minor int64) string {
	if minor > 0 {
		return "+" + b.money(minor)
	}
	return b.money(minor)
}

// entryLine renders "−250 ₽ · coffee · <i>oat latte</i>".
func (b *Bot) entryLine(tx ledger.Transaction, noteLimit int) string {
	s := "<b>" + b.signedMoney(tx.Signed()) + "</b> · " + html.EscapeString(tx.Category)
	if tx.Note != "" {
		s += " · <i>" + html.EscapeString(shorten(tx.Note, noteLimit)) + "</i>"
	}
	return s
}

func (b *Bot) renderSaved(tx ledger.Transaction, today *ledger.Summary) string {
	var sb strings.Builder
	if tx.Kind == ledger.Income {
		sb.WriteString("💰 Received ")
	} else {
		sb.WriteString("✅ Spent ")
	}
	fmt.Fprintf(&sb, "<b>%s</b> · %s", b.money(tx.Amount), html.EscapeString(tx.Category))
	if tx.Note != "" {
		fmt.Fprintf(&sb, "\n<i>%s</i>", html.EscapeString(tx.Note))
	}
	if today != nil && today.Expense > 0 {
		fmt.Fprintf(&sb, "\n\nSpent today: <b>%s</b>", b.money(today.Expense))
	}
	return sb.String()
}

func (b *Bot) renderRemoved(tx ledger.Transaction) string {
	return "🗑 Removed: <s>" + b.entryLine(tx, 60) + "</s>"
}

func (b *Bot) renderReport(p ledger.Period, from, to time.Time, s ledger.Summary) string {
	var sb strings.Builder
	sb.WriteString("📊 " + periodTitle(p, from, to, b.now().In(b.loc)) + "\n\n")
	if s.Count == 0 {
		sb.WriteString("Nothing recorded yet. Send <code>250 coffee</code> to add an expense.")
		return sb.String()
	}
	b.writeSummary(&sb, s)
	return sb.String()
}

func (b *Bot) renderBalance(txs []ledger.Transaction) string {
	if len(txs) == 0 {
		return "💼 <b>Balance</b>\n\nNo entries yet. Send <code>250 coffee</code> to add an expense."
	}
	since := txs[0].CreatedAt.In(b.loc).Format("2 Jan 2006")
	var sb strings.Builder
	fmt.Fprintf(&sb, "💼 <b>Balance</b> · since %s\n\n", since)
	b.writeSummary(&sb, ledger.Summarize(txs))
	return sb.String()
}

// writeSummary renders totals, a category breakdown with bars and the
// entry count.
func (b *Bot) writeSummary(sb *strings.Builder, s ledger.Summary) {
	fmt.Fprintf(sb, "Spent: <b>%s</b>\n", b.money(s.Expense))
	if s.Income > 0 {
		fmt.Fprintf(sb, "Earned: <b>%s</b>\n", b.money(s.Income))
		fmt.Fprintf(sb, "Net: <b>%s</b>\n", b.signedMoney(s.Net()))
	}

	if len(s.Spending) > 0 {
		sb.WriteString("\n<pre>")
		sb.WriteString(b.breakdown(s.Spending, s.Expense))
		sb.WriteString("</pre>\n")
	}
	if len(s.Earnings) > 1 {
		sb.WriteString("\n<b>Income</b>\n")
		for _, c := range s.Earnings {
			fmt.Fprintf(sb, "%s · %s\n", html.EscapeString(c.Name), b.money(c.Amount))
		}
	}
	fmt.Fprintf(sb, "\n<i>%s</i>", plural(s.Count, "entry", "entries"))
}

// breakdown renders an aligned table for a <pre> block:
//
//	coffee  ██████░░░░  62%    760
//	food    ████░░░░░░  38%    470
func (b *Bot) breakdown(cats []ledger.CategoryTotal, total int64) string {
	if len(cats) > topCategories {
		rest := ledger.CategoryTotal{Name: "others"}
		for _, c := range cats[topCategories-1:] {
			rest.Amount += c.Amount
			rest.Count += c.Count
		}
		cats = append(cats[:topCategories-1:topCategories-1], rest)
	}

	nameW, amountW := 0, 0
	amounts := make([]string, len(cats))
	for i, c := range cats {
		nameW = max(nameW, utf8.RuneCountInString(shorten(c.Name, maxNameWidth)))
		amounts[i] = ledger.FormatAmount(c.Amount)
		amountW = max(amountW, utf8.RuneCountInString(amounts[i]))
	}

	var sb strings.Builder
	for i, c := range cats {
		share := float64(c.Amount) / float64(total)
		filled := int(share*barWidth + 0.5)
		if filled == 0 && c.Amount > 0 {
			filled = 1
		}
		fmt.Fprintf(&sb, "%s  %s  %3.0f%%  %s\n",
			pad(html.EscapeString(shorten(c.Name, maxNameWidth)), nameW, false),
			strings.Repeat("█", filled)+strings.Repeat("░", barWidth-filled),
			share*100,
			pad(amounts[i], amountW, true),
		)
	}
	return strings.TrimRight(sb.String(), "\n")
}

func (b *Bot) renderHistory(txs []ledger.Transaction) string {
	if len(txs) == 0 {
		return "🧾 No entries yet. Send <code>250 coffee</code> to add one."
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "🧾 <b>Latest %s</b>\n\n", plural(len(txs), "entry", "entries"))
	now := b.now().In(b.loc)
	for _, tx := range txs {
		at := tx.CreatedAt.In(b.loc)
		layout := "02 Jan 15:04"
		if at.Year() != now.Year() {
			layout = "02 Jan 2006"
		}
		fmt.Fprintf(&sb, "<code>%s</code>  %s\n", at.Format(layout), b.entryLine(tx, 40))
	}
	return strings.TrimRight(sb.String(), "\n")
}

func periodTitle(p ledger.Period, from, to, now time.Time) string {
	switch p {
	case ledger.Week:
		last := to.AddDate(0, 0, -1)
		if from.Month() == last.Month() {
			return fmt.Sprintf("<b>This week</b> · %d – %s", from.Day(), last.Format("2 Jan"))
		}
		return fmt.Sprintf("<b>This week</b> · %s – %s", from.Format("2 Jan"), last.Format("2 Jan"))
	case ledger.Month:
		return "<b>" + from.Format("January 2006") + "</b>"
	default:
		return "<b>Today</b> · " + now.Format("Mon, 2 Jan")
	}
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

func shorten(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n-1]) + "…"
}

// pad pads s to width runes. s may contain HTML entities, which count as
// one visible character each.
func pad(s string, width int, right bool) string {
	n := utf8.RuneCountInString(html.UnescapeString(s))
	if n >= width {
		return s
	}
	fill := strings.Repeat(" ", width-n)
	if right {
		return fill + s
	}
	return s + fill
}
