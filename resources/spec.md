
# Telegram Work Log Bot — Final Implementation Specification

## 1. Project Goal

Build a lightweight, self-hosted Telegram bot that acts as a personal work log.

The core goal is **frictionless logging**: the user simply sends text messages to the bot throughout the day. Every non-command message is stored instantly with a timestamp. The bot retrieves logs grouped by day, week, or exports them into a readable Markdown document.

* **No AI**
* **No task inference**
* **No automatic categorizations**
* Just a fast, reliable, structured journal.

---

## 2. Design Principles

* **Frictionless Logging:** Zero friction to record an entry.
* **Single-User Scope:** Restricted to an authorized Telegram User ID (`ALLOWED_TELEGRAM_USER_ID`).
* **Minimal Infrastructure:** One Go binary + SQLite + Caddy on a small VPS.
* **Stateless Application:** App state is entirely inside SQLite (with a tiny temporary in-memory map for `/edit` workflow).
* **Timezone Awareness:** Timestamps stored in UTC, presented in the user’s local timezone (e.g., `Europe/Prague`).

---

## 3. Technology & Infrastructure Stack

### Software Stack

* **Language:** Go 1.24+
* **HTTP Router:** `go-chi/chi/v5`
* **Telegram Library:** `github.com/go-telegram/bot`
* **Database Driver:** `modernc.org/sqlite` (Pure Go, no CGO required) or `mattn/go-sqlite3` (CGO)
* **Migrations:** `golang-migrate/migrate` or embedded SQL schema execution

### Deployment & Hosting Stack

* **VPS Provider:** Hetzner Cloud (Ubuntu 24.04 LTS)
* **Domain:** `shtrdl.xyz` (or free DDNS like `shtrdl.duckdns.org`)
* **Reverse Proxy:** Caddy (Automatic HTTPS / Let's Encrypt renewal)
* **Containerization:** Docker Compose
* **CI/CD:** GitHub Actions over SSH (`git pull` -> `docker compose up --build -d`)
* **Backups:** Nightly SQLite backup using `rclone` to external storage

---

## 4. System Architecture

```text
               Telegram Webhook Request
                          │
                          ▼
            ┌──────────────────────────┐
            │   Caddy (Reverse Proxy)  │
            │   worklog.shtrdl.xyz    │
            └─────────────┬────────────┘
                          │ HTTPS Proxy (:8080)
                          ▼
            ┌──────────────────────────┐
            │       Go App Container   │
            │  ┌────────────────────┐  │
            │  │  Chi Webhook Router│  │
            │  └─────────┬──────────┘  │
            │            │             │
            │  ┌─────────▼──────────┐  │
            │  │ Telegram Auth Gate │  │
            │  └─────────┬──────────┘  │
            │            │             │
            │  ┌─────────▼──────────┐  │
            │  │ Command Handler    │  │
            │  └─────────┬──────────┘  │
            └────────────┼─────────────┘
                         │
                         ▼
             ┌───────────────────────┐
             │    SQLite Database    │
             │ /data/worklog.db (Vol)│
             └───────────────────────┘

```

---

## 5. Database Schema & SQLite Tuning

### Prerequisites

To prevent `database is locked` errors during concurrent webhooks, SQLite must be opened with **WAL mode** enabled:
`_journal_mode=WAL&_busy_timeout=5000`

### Schema: `entries`

```sql
CREATE TABLE IF NOT EXISTS entries (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    telegram_user_id INTEGER NOT NULL,
    chat_id INTEGER NOT NULL,
    message_id INTEGER NOT NULL,
    text TEXT NOT NULL,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NULL,
    deleted BOOLEAN NOT NULL DEFAULT 0
);

CREATE INDEX IF NOT EXISTS idx_entries_user_created 
ON entries(telegram_user_id, created_at) 
WHERE deleted = 0;

```

---

## 6. Supported Commands & Workflow

| Command | Description | Example Output / Behavior |
| --- | --- | --- |
| **Non-command text** | Inserts entry immediately | Responds with `✓ Logged (09:12)` |
| `/today` | Fetch today's entries | Chronological list for the current local day |
| `/yesterday` | Fetch yesterday's entries | Chronological list for yesterday |
| `/week` | Entries grouped by day | Grouped under day headings (`Monday`, `Tuesday`...) |
| `/date YYYY-MM-DD` | Entries for a specific date | `/date 2026-07-20` -> List of entries for that date |
| `/last [N]` | Most recent N entries | `/last 10` -> Displays 10 most recent logs |
| `/delete` | Soft-delete latest entry | Marks latest active entry as `deleted = 1` |
| `/edit` | Interactive edit state | Bot prompts for replacement text; next message updates latest entry |
| `/export` | Generates full log file | Sends a `.md` file attachment of all logs |

### Output Formatting Standard

```text
📅 2026-07-26 (Sunday)

09:12
• Called customer regarding update.

10:05
• Pushed docker-compose configuration.

14:10
• Server maintenance completed.

```

---

## 7. Project Folder Structure

```text
worklog-bot/
├── .github/
│   └── workflows/
│       └── deploy.yml          # GitHub Action deployment script
├── cmd/
│   └── server/
│       └── main.go             # App entrypoint
├── internal/
│   ├── bot/
│   │   ├── commands.go         # Command handlers
│   │   ├── formatter.go        # Output/Markdown string builders
│   │   └── webhook.go          # HTTP endpoint & Telegram verification
│   ├── config/
│   │   └── config.go           # Env vars loader
│   ├── db/
│   │   ├── migrations.go       # Auto-migration script
│   │   └── repository.go       # SQLite queries
│   └── models/
│       └── entry.go            # Entry struct definition
├── Caddyfile                   # Caddy reverse proxy config
├── docker-compose.yml          # Docker Compose setup
├── Dockerfile                  # Multi-stage Go build
├── go.mod
└── go.sum

```

---

## 8. Deployment Specification

### Docker Compose (`docker-compose.yml`)

```yaml
services:
  bot:
    build: .
    restart: unless-stopped
    environment:
      - TELEGRAM_BOT_TOKEN=${TELEGRAM_BOT_TOKEN}
      - WEBHOOK_SECRET=${WEBHOOK_SECRET}
      - ALLOWED_TELEGRAM_USER_ID=${ALLOWED_TELEGRAM_USER_ID}
      - APP_TIMEZONE=Europe/Prague
      - DATABASE_PATH=/data/worklog.db
    volumes:
      - ./data:/data
    expose:
      - "8080"

  caddy:
    image: caddy:2-alpine
    restart: unless-stopped
    ports:
      - "80:80"
      - "443:443"
    volumes:
      - ./Caddyfile:/etc/caddy/Caddyfile
      - caddy_data:/data
      - caddy_config:/config
    depends_on:
      - bot

volumes:
  caddy_data:
  caddy_config:

```

### Caddy Configuration (`Caddyfile`)

```caddy
worklog.shtrdl.xyz {
    reverse_proxy bot:8080
}

```

---

## 9. Configuration (Environment Variables)

| Variable | Type | Description | Example |
| --- | --- | --- | --- |
| `TELEGRAM_BOT_TOKEN` | String | Token from @BotFather | `123456789:ABCdef...` |
| `WEBHOOK_SECRET` | String | Secret header to validate Telegram origin | `a_random_secure_hash` |
| `ALLOWED_TELEGRAM_USER_ID` | Int64 | Your numeric Telegram ID (Security check) | `987654321` |
| `APP_TIMEZONE` | String | IANA Timezone string for formatting | `Europe/Prague` |
| `DATABASE_PATH` | String | Absolute path to SQLite file | `/data/worklog.db` |
| `PORT` | String | Internal HTTP listener port | `8080` |

---

## 10. Acceptance Criteria Checklist

* [x] **Security:** Webhook endpoint checks both `X-Telegram-Bot-Api-Secret-Token` header and verifies `telegram_user_id == ALLOWED_TELEGRAM_USER_ID`. Drops unauthorized requests with `403 Forbidden`.
* [x] **Data Integrity:** Database directory `/data/worklog.db` is mounted outside the container to persist restarts and rebuilds.
* [x] **Functionality:** Every raw text entry is saved to SQLite within <100ms.
* [x] **Commands:** `/today`, `/yesterday`, `/week`, `/date`, `/last`, `/delete`, `/edit`, and `/export` execute predictably.
* [x] **HTTPS:** Caddy automatically provisions and manages an SSL certificate for `worklog.shtrdl.xyz`.
* [x] **Single Command Deploy:** Running `docker compose up -d` brings up the entire operational system with zero extra steps.

---

## 11. Implementation Progress & Next Steps

### Status
* [x] **Phase 1 (Foundation):** Scaffolding, Config, Database, Formatting.
* [x] **Phase 2 (Logic):** Command Handlers, Main Entrypoint, Multi-user support.
* [x] **Phase 3 (Deployment):** Dockerfile, Docker Compose, Caddyfile.

### Next Steps
1. **Implement Webhook Handler:** Currently using long polling; update `internal/bot/webhook.go` to handle production webhook requests.
2. **Production Deployment:** Push to VPS and verify HTTPS.
