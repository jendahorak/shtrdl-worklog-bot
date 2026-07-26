package bot

import (
	"fmt"
	"strings"
	"time"

	"github.com/jendahorak/worklog_telegram_bot/internal/models"
)

// FormatEntriesForDay formats a list of entries for a specific day.
func FormatEntriesForDay(entries []models.Entry, date time.Time, loc *time.Location) string {
	localDate := date.In(loc)
	header := fmt.Sprintf("📅 %s (%s)\n", localDate.Format("2006-01-02"), localDate.Format("Monday"))

	if len(entries) == 0 {
		return header + "\nNo entries recorded for this day."
	}

	var sb strings.Builder
	sb.WriteString(header)

	for _, entry := range entries {
		sb.WriteString("\n")
		// Convert database UTC time to local timezone
		localTime := entry.CreatedAt.In(loc)
		sb.WriteString(localTime.Format("15:04"))
		sb.WriteString("\n• ")
		sb.WriteString(entry.Text)
		sb.WriteString("\n")
	}

	return sb.String()
}

// FormatEntriesGroupedByDay formats entries grouped by day, which is perfect for `/week`.
func FormatEntriesGroupedByDay(entries []models.Entry, loc *time.Location) string {
	if len(entries) == 0 {
		return "No entries recorded for this period."
	}

	var sb strings.Builder

	// Group entries by date string (YYYY-MM-DD) in the user's local timezone
	type dayGroup struct {
		date    time.Time
		entries []models.Entry
	}

	var groups []dayGroup
	var currentGroup *dayGroup

	for _, entry := range entries {
		localTime := entry.CreatedAt.In(loc)
		// Truncate to start of local day
		localDay := time.Date(localTime.Year(), localTime.Month(), localTime.Day(), 0, 0, 0, 0, loc)

		if currentGroup == nil || !currentGroup.date.Equal(localDay) {
			groups = append(groups, dayGroup{
				date:    localDay,
				entries: []models.Entry{entry},
			})
			currentGroup = &groups[len(groups)-1]
		} else {
			currentGroup.entries = append(currentGroup.entries, entry)
		}
	}

	for i, group := range groups {
		if i > 0 {
			sb.WriteString("\n\n")
		}
		sb.WriteString(FormatEntriesForDay(group.entries, group.date, loc))
	}

	return sb.String()
}

// GenerateMarkdownExport generates a clean, readable Markdown document of all logs.
func GenerateMarkdownExport(entries []models.Entry, loc *time.Location) string {
	if len(entries) == 0 {
		return "# Work Log Export\n\nNo entries recorded yet."
	}

	var sb strings.Builder
	sb.WriteString("# Work Log Export\n\nGenerated on: " + time.Now().In(loc).Format("2006-01-02 15:04 MST") + "\n\n")

	sb.WriteString(FormatEntriesGroupedByDay(entries, loc))
	sb.WriteString("\n")

	return sb.String()
}
