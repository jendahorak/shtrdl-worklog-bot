package models

import "time"

// Entry represents a single work log entry.
type Entry struct {
	ID             int64      `json:"id"`
	TelegramUserID int64      `json:"telegram_user_id"`
	ChatID         int64      `json:"chat_id"`
	MessageID      int64      `json:"message_id"`
	Text           string     `json:"text"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      *time.Time `json:"updated_at,omitempty"`
	Deleted        bool       `json:"deleted"`
}
