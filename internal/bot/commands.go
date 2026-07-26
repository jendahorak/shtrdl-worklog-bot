package bot

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	tg "github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
	"github.com/jendahorak/worklog_telegram_bot/internal/config"
	"github.com/jendahorak/worklog_telegram_bot/internal/db"
	worklogModels "github.com/jendahorak/worklog_telegram_bot/internal/models"
)

type Handler struct {
	repo *db.Repository
	cfg  *config.Config
	// editState stores the message ID being edited (minimal in-memory state)
	editState map[int64]bool
}

func NewHandler(repo *db.Repository, cfg *config.Config) *Handler {
	return &Handler{
		repo:      repo,
		cfg:       cfg,
		editState: make(map[int64]bool),
	}
}

// Middleware: Auth check
func (h *Handler) AuthMiddleware(next tg.HandlerFunc) tg.HandlerFunc {
	return func(ctx context.Context, b *tg.Bot, update *models.Update) {
		if update.Message == nil {
			return
		}
		if !h.cfg.AllowedTelegramUserIDs[update.Message.From.ID] {
			fmt.Printf("Unauthorized access attempt from user ID: %d\n", update.Message.From.ID)
			return
		}
		next(ctx, b, update)
	}
}

// DefaultHandler handles non-command text (Logging)
func (h *Handler) DefaultHandler(ctx context.Context, b *tg.Bot, update *models.Update) {
	if update.Message == nil || update.Message.Text == "" {
		return
	}

	// Handle the /edit workflow if user is in edit state
	if h.editState[update.Message.From.ID] {
		h.handleEditSubmission(ctx, b, update)
		return
	}

	entry := &worklogModels.Entry{
		TelegramUserID: update.Message.From.ID,
		ChatID:         update.Message.Chat.ID,
		MessageID:      int64(update.Message.ID),
		Text:           update.Message.Text,
		CreatedAt:      time.Unix(int64(update.Message.Date), 0),
	}

	err := h.repo.InsertEntry(ctx, entry)
	if err != nil {
		b.SendMessage(ctx, &tg.SendMessageParams{
			ChatID: update.Message.Chat.ID,
			Text:   "❌ Error saving entry.",
		})
		return
	}

	localTime := entry.CreatedAt.In(h.cfg.AppTimezone)
	b.SendMessage(ctx, &tg.SendMessageParams{
		ChatID: update.Message.Chat.ID,
		Text:   fmt.Sprintf("✅ Logged (%s)", localTime.Format("15:04")),
	})
}

func (h *Handler) TodayHandler(ctx context.Context, b *tg.Bot, update *models.Update) {
	now := time.Now().In(h.cfg.AppTimezone)
	startOfDay := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, h.cfg.AppTimezone)
	endOfDay := startOfDay.Add(24 * time.Hour)

	entries, err := h.repo.GetEntriesByTimeRange(ctx, update.Message.From.ID, startOfDay, endOfDay)
	if err != nil {
		b.SendMessage(ctx, &tg.SendMessageParams{ChatID: update.Message.Chat.ID, Text: "❌ Error fetching entries."})
		return
	}

	resp := FormatEntriesForDay(entries, startOfDay, h.cfg.AppTimezone)
	b.SendMessage(ctx, &tg.SendMessageParams{ChatID: update.Message.Chat.ID, Text: resp})
}

func (h *Handler) YesterdayHandler(ctx context.Context, b *tg.Bot, update *models.Update) {
	now := time.Now().In(h.cfg.AppTimezone)
	yesterday := now.AddDate(0, 0, -1)
	startOfDay := time.Date(yesterday.Year(), yesterday.Month(), yesterday.Day(), 0, 0, 0, 0, h.cfg.AppTimezone)
	endOfDay := startOfDay.Add(24 * time.Hour)

	entries, err := h.repo.GetEntriesByTimeRange(ctx, update.Message.From.ID, startOfDay, endOfDay)
	if err != nil {
		b.SendMessage(ctx, &tg.SendMessageParams{ChatID: update.Message.Chat.ID, Text: "❌ Error fetching entries."})
		return
	}

	resp := FormatEntriesForDay(entries, startOfDay, h.cfg.AppTimezone)
	b.SendMessage(ctx, &tg.SendMessageParams{ChatID: update.Message.Chat.ID, Text: resp})
}

func (h *Handler) LastHandler(ctx context.Context, b *tg.Bot, update *models.Update) {
	limit := 10
	parts := strings.Fields(update.Message.Text)
	if len(parts) > 1 {
		if l, err := strconv.Atoi(parts[1]); err == nil && l > 0 {
			limit = l
		}
	}

	entries, err := h.repo.GetLastNEntries(ctx, update.Message.From.ID, limit)
	if err != nil {
		b.SendMessage(ctx, &tg.SendMessageParams{ChatID: update.Message.Chat.ID, Text: "❌ Error fetching entries."})
		return
	}

	if len(entries) == 0 {
		b.SendMessage(ctx, &tg.SendMessageParams{ChatID: update.Message.Chat.ID, Text: "No entries found."})
		return
	}

	resp := "Recent entries:\n\n" + FormatEntriesGroupedByDay(entries, h.cfg.AppTimezone)
	b.SendMessage(ctx, &tg.SendMessageParams{ChatID: update.Message.Chat.ID, Text: resp})
}

func (h *Handler) DeleteHandler(ctx context.Context, b *tg.Bot, update *models.Update) {
	latest, err := h.repo.GetLatestEntry(ctx, update.Message.From.ID)
	if err != nil || latest == nil {
		b.SendMessage(ctx, &tg.SendMessageParams{ChatID: update.Message.Chat.ID, Text: "No entries to delete."})
		return
	}

	err = h.repo.SoftDeleteEntry(ctx, latest.ID)
	if err != nil {
		b.SendMessage(ctx, &tg.SendMessageParams{ChatID: update.Message.Chat.ID, Text: "❌ Error deleting entry."})
		return
	}

	b.SendMessage(ctx, &tg.SendMessageParams{
		ChatID: update.Message.Chat.ID,
		Text:   fmt.Sprintf("🗑 Deleted: \"%s\"", latest.Text),
	})
}

func (h *Handler) EditHandler(ctx context.Context, b *tg.Bot, update *models.Update) {
	latest, err := h.repo.GetLatestEntry(ctx, update.Message.From.ID)
	if err != nil || latest == nil {
		b.SendMessage(ctx, &tg.SendMessageParams{ChatID: update.Message.Chat.ID, Text: "No entries to edit."})
		return
	}

	h.editState[update.Message.From.ID] = true
	b.SendMessage(ctx, &tg.SendMessageParams{
		ChatID: update.Message.Chat.ID,
		Text:   fmt.Sprintf("📝 Editing latest entry:\n\n\"%s\"\n\nSend the new text now.", latest.Text),
	})
}

func (h *Handler) handleEditSubmission(ctx context.Context, b *tg.Bot, update *models.Update) {
	delete(h.editState, update.Message.From.ID)

	latest, err := h.repo.GetLatestEntry(ctx, update.Message.From.ID)
	if err != nil || latest == nil {
		return
	}

	err = h.repo.UpdateEntryText(ctx, latest.ID, update.Message.Text)
	if err != nil {
		b.SendMessage(ctx, &tg.SendMessageParams{ChatID: update.Message.Chat.ID, Text: "❌ Error updating entry."})
		return
	}

	b.SendMessage(ctx, &tg.SendMessageParams{ChatID: update.Message.Chat.ID, Text: "✅ Updated."})
}

func (h *Handler) ExportHandler(ctx context.Context, b *tg.Bot, update *models.Update) {
	entries, err := h.repo.GetAllEntries(ctx, update.Message.From.ID)
	if err != nil {
		b.SendMessage(ctx, &tg.SendMessageParams{ChatID: update.Message.Chat.ID, Text: "❌ Error exporting."})
		return
	}

	md := GenerateMarkdownExport(entries, h.cfg.AppTimezone)
	fileName := fmt.Sprintf("worklog_%s.md", time.Now().Format("2006-01-02"))

	b.SendDocument(ctx, &tg.SendDocumentParams{
		ChatID: update.Message.Chat.ID,
		Document: &models.InputFileUpload{
			Filename: fileName,
			Data:     strings.NewReader(md),
		},
	})
}
