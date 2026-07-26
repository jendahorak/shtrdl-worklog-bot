package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"

	tg "github.com/go-telegram/bot"
	"github.com/jendahorak/worklog_telegram_bot/internal/bot"
	"github.com/jendahorak/worklog_telegram_bot/internal/config"
	"github.com/jendahorak/worklog_telegram_bot/internal/db"
)

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()

	// 1. Load config
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("Failed to load config: %v", err)
	}

	// 2. Initialize DB
	repo, err := db.NewRepository(cfg.DatabasePath)
	if err != nil {
		log.Fatalf("Failed to open database: %v", err)
	}
	defer repo.Close()

	// 3. Run migrations
	if err := db.Migrate(ctx, repo.DB()); err != nil {
		log.Fatalf("Migration failed: %v", err)
	}

	// 4. Initialize Handlers
	h := bot.NewHandler(repo, cfg)

	// 5. Initialize Bot
	opts := []tg.Option{
		tg.WithDefaultHandler(h.AuthMiddleware(h.DefaultHandler)),
	}

	b, err := tg.New(cfg.TelegramBotToken, opts...)
	if err != nil {
		log.Fatalf("Failed to create bot: %v", err)
	}

	// Register commands
	b.RegisterHandler(tg.HandlerTypeMessageText, "/today", tg.MatchTypeExact, h.AuthMiddleware(h.TodayHandler))
	b.RegisterHandler(tg.HandlerTypeMessageText, "/yesterday", tg.MatchTypeExact, h.AuthMiddleware(h.YesterdayHandler))
	b.RegisterHandler(tg.HandlerTypeMessageText, "/last", tg.MatchTypePrefix, h.AuthMiddleware(h.LastHandler))
	b.RegisterHandler(tg.HandlerTypeMessageText, "/delete", tg.MatchTypeExact, h.AuthMiddleware(h.DeleteHandler))
	b.RegisterHandler(tg.HandlerTypeMessageText, "/edit", tg.MatchTypeExact, h.AuthMiddleware(h.EditHandler))
	b.RegisterHandler(tg.HandlerTypeMessageText, "/export", tg.MatchTypeExact, h.AuthMiddleware(h.ExportHandler))

	fmt.Println("Bot is starting (Long Polling)...")
	b.Start(ctx)
}
