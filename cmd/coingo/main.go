// Command coingo runs the Coin-Go Telegram bot.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"
	_ "time/tzdata" // time zones work even in minimal containers

	"github.com/Uuenu/Coin-Go/internal/bot"
	"github.com/Uuenu/Coin-Go/internal/config"
	"github.com/Uuenu/Coin-Go/internal/storage"
	"github.com/Uuenu/Coin-Go/internal/storage/memory"
	"github.com/Uuenu/Coin-Go/internal/storage/mongostore"
	"github.com/Uuenu/Coin-Go/internal/telegram"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "coingo:", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	log := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: cfg.LogLevel}))

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	store, err := openStore(ctx, cfg)
	if err != nil {
		return err
	}
	defer func() {
		closeCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := store.Close(closeCtx); err != nil {
			log.Warn("closing storage", "err", err)
		}
	}()
	log.Info("storage ready", "backend", cfg.Storage)

	api := telegram.New(cfg.Token)
	me, err := api.GetMe(ctx)
	if err != nil {
		return fmt.Errorf("check bot token: %w", err)
	}
	if err := api.SetMyCommands(ctx, bot.Commands); err != nil {
		log.Warn("could not register the command menu", "err", err)
	}

	b := bot.New(api, store, bot.Options{
		Location: cfg.Location,
		Currency: cfg.Currency,
		Logger:   log,
	})
	log.Info("bot started", "username", "@"+me.Username, "timezone", cfg.Location.String())
	return b.Run(ctx, api)
}

func openStore(ctx context.Context, cfg config.Config) (storage.Store, error) {
	if cfg.Storage == "memory" {
		return memory.New(), nil
	}
	return mongostore.Open(ctx, cfg.MongoURI, cfg.MongoDB)
}
