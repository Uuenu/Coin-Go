# Coin-Go

A Telegram bot that tracks your spending. Send it a number and it's recorded. No forms, no apps, no spreadsheets.

```
you   250 coffee oat latte
bot   ✅ Spent 250 ₽ · coffee
      oat latte

      Spent today: 1 230 ₽
      [ ↩️ Undo ]  [ 📊 Today ]
```

```
you   /month
bot   📊 December 2026

      Spent: 20 040 ₽
      Earned: 80 000 ₽
      Net: +59 960 ₽

      travel     ███████░░░   75%  15 000
      rent       ██░░░░░░░░   17%   3 500
      groceries  █░░░░░░░░░    6%   1 200
      coffee     █░░░░░░░░░    2%     340

      6 entries
      [ Today ]  [ Week ]  [ · Month · ]
```

## Using it

| You send | What happens |
|---|---|
| `250` | Expense of 250 in *other* |
| `250 coffee` | Expense in *coffee* |
| `12,99 books Dune` | 12.99 in *books*, note “Dune” (comma or dot) |
| `1.5k rent` | 1 500 in *rent* (`k` or `к` = thousand) |
| `+50000 salary` | Income |
| `/today` `/week` `/month` | Totals and a per-category breakdown; buttons switch the period in place |
| `/balance` | Everything since your first entry |
| `/history` · `/history 20` | Latest entries |
| `/undo` | Removes the last entry (or tap **↩️ Undo** under any entry) |
| `/export` | All entries as a CSV file |

The first word after the amount is the category, and the rest is a free-form note. Each chat keeps its own ledger, so you can add the bot to a group and track shared expenses.

## Running

1. Create a bot with [@BotFather](https://t.me/BotFather) and copy its token.
2. `cp .env.example .env` and set `TELEGRAM_TOKEN` (and probably `TIMEZONE` and `CURRENCY`).
3. Start it:

```sh
docker compose up -d --build      # bot + MongoDB
# or, with Go 1.25+:
make run-memory                   # no database, data lives until restart
make run                          # against MongoDB from MONGO_URI
```

### Configuration

| Variable | Default | |
|---|---|---|
| `TELEGRAM_TOKEN` | (required) | From @BotFather |
| `TIMEZONE` | `UTC` | IANA name, decides when "today" starts, e.g. `Europe/Moscow` |
| `CURRENCY` | (none) | Shown after amounts: `₽`, `$`, `EUR`… |
| `STORAGE` | `mongo` | `mongo` or `memory` |
| `MONGO_URI` | `mongodb://localhost:27017` | |
| `MONGO_DB` | `coingo` | |
| `LOG_LEVEL` | `info` | `debug`, `info`, `warn`, `error` |

## How it works

```
cmd/coingo            wiring, config, graceful shutdown
internal/
  ledger              domain: parsing "1.5k rent", money, periods, summaries (no I/O)
  bot                 updates → commands → replies; long polling with backoff
  telegram            small Bot API client (no third-party deps)
  storage             Store interface + shared contract tests
    memory            in-process implementation
    mongostore        MongoDB implementation
```

- **Money is stored as integer minor units** (kopecks/cents), so totals never drift the way floats do.
- **Every query is scoped to the chat.** A forwarded button can't touch another chat's data.
- **Saving can't be duplicated by an error message.** Once an entry is stored, the bot never replies "try again".
- **Resilient polling.** It backs off exponentially on network errors, respects Telegram's `retry_after`, and finishes the update it's handling before shutting down on SIGTERM.
- **Safe output.** User text is HTML-escaped, the token is scrubbed from error logs, and CSV export guards against formula injection.

## Development

```sh
make test         # unit tests with the race detector
make test-mongo   # also runs the storage contract against a real MongoDB (Docker)
make lint
```
