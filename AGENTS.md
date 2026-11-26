# AGENTS.md

## Project Overview
`utrack` is a lightweight, low-overhead time tracking daemon and local web dashboard for Sway on Arch Linux.
It tracks active focused applications and window titles with zero polling via Sway's native IPC UNIX socket, and tracks audio/video playback sessions via D-Bus MPRIS2.

## Architecture & Key Principles
1. **Performance First:**
   - Event-driven via `$SWAYSOCK` (`["window", "workspace", "tick"]`) rather than polling tree dumps.
   - D-Bus signal subscription for MPRIS2 (`PropertiesChanged` on `/org/mpris/MediaPlayer2`).
   - Low memory footprint (~8–15 MB RSS) and zero idle CPU cycles.
   - 5-second window title debounce to prevent DB churn from rapid title mutations (e.g. video timestamps).
2. **Raw Storage & Dynamic Categorization:**
   - SQLite (WAL mode) stores raw events only — the daemon performs zero categorization and does not depend on `rules.json`:
     - `activities`: raw `app_id`, window `title`, `start_time`, `end_time`, `duration_s`.
     - `media_sessions`: raw `player_id`, track `title`, `url`, `start_time`, `end_time`, `duration_s`.
   - `utrack web` compiles `rules` and `media_rules` (`~/.config/utrack/rules.json`) in memory and evaluates them at query time (< 1 ms).
   - `utrack web` checks `rules.json` mtime on request and hot-reloads automatically; daemon restarts are never needed for rule edits.
3. **Minimal Dependencies (Zero-CGO):**
   - Standard Go library wherever possible; must compile cleanly with `go build -o utrack ./cmd/utrack` with no C compiler.
   - Custom Sway IPC client (`i3-ipc` 14-byte binary framing + JSON).
   - Pure Go D-Bus MPRIS client (`github.com/godbus/dbus/v5`).
   - Pure Go SQLite driver (`modernc.org/sqlite`).
   - Vanilla HTML5/CSS/Canvas UI embedded via `//go:embed` (no npm, bundlers, or JS frameworks).
4. **Robustness & Reliability:**
   - Single-instance enforcement via POSIX `flock`.
   - 60-second heartbeat flushes, clean flush on `SIGINT`/`SIGTERM`/`SIGHUP`, and wall-clock sleep/suspend gap detection (> 90s discarded).
   - Named `pause`/`resume` reasons (via Sway IPC tick events) for overlapping lock-screen and suspend hooks (`swayidle`).
   - Desktop notifications (`notify-send`) on unrecoverable daemon errors.

## Database Schema
```sql
CREATE TABLE IF NOT EXISTS activities (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    app_id TEXT NOT NULL,
    title TEXT NOT NULL,
    start_time INTEGER NOT NULL,
    end_time INTEGER NOT NULL,
    duration_s INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_activities_start ON activities(start_time);
CREATE INDEX IF NOT EXISTS idx_activities_app ON activities(app_id);

CREATE TABLE IF NOT EXISTS media_sessions (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    player_id TEXT NOT NULL,
    title TEXT NOT NULL,
    url TEXT NOT NULL DEFAULT '',
    start_time INTEGER NOT NULL,
    end_time INTEGER NOT NULL,
    duration_s INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_media_start ON media_sessions(start_time);
CREATE INDEX IF NOT EXISTS idx_media_player ON media_sessions(player_id);
```

## Coding & Project Preferences
- **No legacy / migration code:** Personal single-user project. When DB schemas or internal APIs change, update directly — do not write schema migrations or backward-compatibility layers.
- **Simple & direct:** Prioritize readable, compact code over clever abstractions or unnecessary interfaces. Wrap errors with context.
- **Scope discipline:** Keep deferred ideas (keystroke tracking, TUI/native GUI) out unless explicitly requested.
- **Do not inspect `sway-timetracker/`:** Gitignored reference folder; do not read or copy from it.

## CLI Subcommands
- `utrack daemon`: Runs the background Sway IPC + MPRIS2 listener and writes raw intervals to SQLite.
- `utrack web [--port 8080] [--no-open]`: Starts the local web dashboard, auto-opens default browser (`$BROWSER` / `xdg-open`), exits on `Ctrl+C`.
- `utrack pause [REASON]` / `utrack resume [REASON]`: Pauses/resumes tracking under named reasons; resumes only when all reasons clear.
- `utrack status`: Shows daemon status, DB path, and today's summary.
- `utrack clear [--force]`: Clears all tracked records and vacuums SQLite.

## File Structure
- `cmd/utrack/main.go`: CLI entrypoint and Sway IPC event dispatch.
- `internal/ipc/`: Sway IPC client (framing, event subscription, tree queries, tick commands).
- `internal/mpris/`: MPRIS2 D-Bus listener for media playback sessions.
- `internal/rules/`: Regex categorization for window titles and MPRIS media (`rules.json`).
- `internal/storage/`: SQLite WAL connection, schema init, raw inserts, and query helpers.
- `internal/tracker/`: Focus/title state machine, 5s debounce, pause tracking, and sleep detection.
- `internal/web/`: Embedded HTTP server, REST endpoints, dynamic categorization, and vanilla JS/CSS/Canvas UI.
- `internal/lock/`: Single-instance `flock` wrapper.

## Environment & Paths
- Sway socket: `$SWAYSOCK` (fallback: `I3SOCK`).
- Database: `$XDG_DATA_HOME/utrack/utrack.db` (fallback: `~/.local/share/utrack/utrack.db`).
- Lock file: `$XDG_RUNTIME_DIR/utrack.lock` (fallback: `~/.local/share/utrack/utrack.lock`).
- Rules config: `$XDG_CONFIG_HOME/utrack/rules.json` (fallback: `~/.config/utrack/rules.json`).

## Development Commands
```bash
go test ./...
go build -o utrack ./cmd/utrack
go install ./cmd/utrack
```
