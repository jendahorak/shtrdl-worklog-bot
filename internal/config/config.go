package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

// Config holds the application configuration.
type Config struct {
	TelegramBotToken       string
	WebhookSecret          string
	AllowedTelegramUserIDs map[int64]bool
	AppTimezone            *time.Location
	DatabasePath           string
	Port                   string
}

// Load loads and validates the configuration from environment variables.
func Load() (*Config, error) {
	// Try to load .env file, but don't error if it's missing (useful for Docker/Prod)
	_ = godotenv.Load()

	token := os.Getenv("TELEGRAM_BOT_TOKEN")
	if token == "" {
		return nil, fmt.Errorf("TELEGRAM_BOT_TOKEN is required")
	}

	webhookSecret := os.Getenv("WEBHOOK_SECRET")
	if webhookSecret == "" {
		return nil, fmt.Errorf("WEBHOOK_SECRET is required")
	}

	allowedIDsStr := os.Getenv("ALLOWED_TELEGRAM_USER_ID")
	if allowedIDsStr == "" {
		return nil, fmt.Errorf("ALLOWED_TELEGRAM_USER_ID is required")
	}

	allowedIDs := make(map[int64]bool)
	for _, idStr := range strings.Split(allowedIDsStr, ",") {
		idStr = strings.TrimSpace(idStr)
		id, err := strconv.ParseInt(idStr, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("invalid ID in ALLOWED_TELEGRAM_USER_ID '%s': %w", idStr, err)
		}
		allowedIDs[id] = true
	}

	timezoneStr := os.Getenv("APP_TIMEZONE")
	if timezoneStr == "" {
		timezoneStr = "Europe/Prague" // default to Europe/Prague as per spec
	}
	loc, err := time.LoadLocation(timezoneStr)
	if err != nil {
		return nil, fmt.Errorf("invalid APP_TIMEZONE '%s': %w", timezoneStr, err)
	}

	dbPath := os.Getenv("DATABASE_PATH")
	if dbPath == "" {
		dbPath = "worklog.db"
	}

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	return &Config{
		TelegramBotToken:       token,
		WebhookSecret:          webhookSecret,
		AllowedTelegramUserIDs: allowedIDs,
		AppTimezone:            loc,
		DatabasePath:           dbPath,
		Port:                   port,
	}, nil
}
