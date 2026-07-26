package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/jendahorak/worklog_telegram_bot/internal/models"
	_ "modernc.org/sqlite" // Register modernc sqlite driver
)

// Repository manages database access.
type Repository struct {
	db *sql.DB
}

// NewRepository opens a new SQLite connection with the recommended WAL configuration.
func NewRepository(dbPath string) (*Repository, error) {
	// Enable WAL mode and set busy timeout (5000ms) to prevent database locking issues.
	dsn := fmt.Sprintf("%s?_journal_mode=WAL&_busy_timeout=5000", dbPath)
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("failed to open database: %w", err)
	}

	// Verify connection
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, fmt.Errorf("failed to ping database: %w", err)
	}

	return &Repository{db: db}, nil
}

// Close closes the database connection.
func (r *Repository) Close() error {
	return r.db.Close()
}

// DB returns the underlying sql.DB connection.
func (r *Repository) DB() *sql.DB {
	return r.db
}

// InsertEntry stores a new work log entry.
func (r *Repository) InsertEntry(ctx context.Context, entry *models.Entry) error {
	query := `
		INSERT INTO entries (telegram_user_id, chat_id, message_id, text, created_at)
		VALUES (?, ?, ?, ?, ?)
		RETURNING id, created_at
	`
	// If created_at is zero time, let SQLite use default or set it to now in UTC
	var createdAt time.Time
	if entry.CreatedAt.IsZero() {
		createdAt = time.Now().UTC()
	} else {
		createdAt = entry.CreatedAt.UTC()
	}

	err := r.db.QueryRowContext(ctx, query,
		entry.TelegramUserID,
		entry.ChatID,
		entry.MessageID,
		entry.Text,
		createdAt,
	).Scan(&entry.ID, &entry.CreatedAt)

	if err != nil {
		return fmt.Errorf("failed to insert entry: %w", err)
	}

	return nil
}

// GetEntriesByTimeRange fetches non-deleted entries for a user within a UTC time range.
func (r *Repository) GetEntriesByTimeRange(ctx context.Context, userID int64, start, end time.Time) ([]models.Entry, error) {
	query := `
		SELECT id, telegram_user_id, chat_id, message_id, text, created_at, updated_at, deleted
		FROM entries
		WHERE telegram_user_id = ?
		  AND created_at >= ?
		  AND created_at < ?
		  AND deleted = 0
		ORDER BY created_at ASC
	`
	rows, err := r.db.QueryContext(ctx, query, userID, start.UTC(), end.UTC())
	if err != nil {
		return nil, fmt.Errorf("failed to query entries by time range: %w", err)
	}
	defer rows.Close()

	var entries []models.Entry
	for rows.Next() {
		var entry models.Entry
		var updatedAt sql.NullTime
		err := rows.Scan(
			&entry.ID,
			&entry.TelegramUserID,
			&entry.ChatID,
			&entry.MessageID,
			&entry.Text,
			&entry.CreatedAt,
			&updatedAt,
			&entry.Deleted,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan entry: %w", err)
		}
		if updatedAt.Valid {
			entry.UpdatedAt = &updatedAt.Time
		}
		entries = append(entries, entry)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error during row iteration: %w", err)
	}

	return entries, nil
}

// GetLastNEntries fetches the last N non-deleted entries for a user, ordered from oldest to newest.
func (r *Repository) GetLastNEntries(ctx context.Context, userID int64, limit int) ([]models.Entry, error) {
	query := `
		SELECT id, telegram_user_id, chat_id, message_id, text, created_at, updated_at, deleted
		FROM entries
		WHERE telegram_user_id = ?
		  AND deleted = 0
		ORDER BY created_at DESC
		LIMIT ?
	`
	rows, err := r.db.QueryContext(ctx, query, userID, limit)
	if err != nil {
		return nil, fmt.Errorf("failed to query last entries: %w", err)
	}
	defer rows.Close()

	var entries []models.Entry
	for rows.Next() {
		var entry models.Entry
		var updatedAt sql.NullTime
		err := rows.Scan(
			&entry.ID,
			&entry.TelegramUserID,
			&entry.ChatID,
			&entry.MessageID,
			&entry.Text,
			&entry.CreatedAt,
			&updatedAt,
			&entry.Deleted,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan entry: %w", err)
		}
		if updatedAt.Valid {
			entry.UpdatedAt = &updatedAt.Time
		}
		entries = append(entries, entry)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error during row iteration: %w", err)
	}

	// Reverse entries so they are in chronological order (oldest to newest)
	for i, j := 0, len(entries)-1; i < j; i, j = i+1, j-1 {
		entries[i], entries[j] = entries[j], entries[i]
	}

	return entries, nil
}

// GetLatestEntry retrieves the single most recent active entry.
func (r *Repository) GetLatestEntry(ctx context.Context, userID int64) (*models.Entry, error) {
	query := `
		SELECT id, telegram_user_id, chat_id, message_id, text, created_at, updated_at, deleted
		FROM entries
		WHERE telegram_user_id = ?
		  AND deleted = 0
		ORDER BY created_at DESC
		LIMIT 1
	`
	var entry models.Entry
	var updatedAt sql.NullTime
	err := r.db.QueryRowContext(ctx, query, userID).Scan(
		&entry.ID,
		&entry.TelegramUserID,
		&entry.ChatID,
		&entry.MessageID,
		&entry.Text,
		&entry.CreatedAt,
		&updatedAt,
		&entry.Deleted,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil // No entries found
		}
		return nil, fmt.Errorf("failed to fetch latest entry: %w", err)
	}
	if updatedAt.Valid {
		entry.UpdatedAt = &updatedAt.Time
	}
	return &entry, nil
}

// SoftDeleteEntry marks a specific entry as deleted.
func (r *Repository) SoftDeleteEntry(ctx context.Context, id int64) error {
	query := `UPDATE entries SET deleted = 1 WHERE id = ?`
	_, err := r.db.ExecContext(ctx, query, id)
	if err != nil {
		return fmt.Errorf("failed to soft delete entry: %w", err)
	}
	return nil
}

// UpdateEntryText updates the text of a specific entry and sets updated_at.
func (r *Repository) UpdateEntryText(ctx context.Context, id int64, text string) error {
	query := `UPDATE entries SET text = ?, updated_at = CURRENT_TIMESTAMP WHERE id = ?`
	_, err := r.db.ExecContext(ctx, query, text, id)
	if err != nil {
		return fmt.Errorf("failed to update entry text: %w", err)
	}
	return nil
}

// GetAllEntries retrieves all active entries for a user, ordered chronologically.
func (r *Repository) GetAllEntries(ctx context.Context, userID int64) ([]models.Entry, error) {
	query := `
		SELECT id, telegram_user_id, chat_id, message_id, text, created_at, updated_at, deleted
		FROM entries
		WHERE telegram_user_id = ?
		  AND deleted = 0
		ORDER BY created_at ASC
	`
	rows, err := r.db.QueryContext(ctx, query, userID)
	if err != nil {
		return nil, fmt.Errorf("failed to query all entries: %w", err)
	}
	defer rows.Close()

	var entries []models.Entry
	for rows.Next() {
		var entry models.Entry
		var updatedAt sql.NullTime
		err := rows.Scan(
			&entry.ID,
			&entry.TelegramUserID,
			&entry.ChatID,
			&entry.MessageID,
			&entry.Text,
			&entry.CreatedAt,
			&updatedAt,
			&entry.Deleted,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan entry: %w", err)
		}
		if updatedAt.Valid {
			entry.UpdatedAt = &updatedAt.Time
		}
		entries = append(entries, entry)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error during row iteration: %w", err)
	}

	return entries, nil
}
