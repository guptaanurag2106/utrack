package storage

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"

	_ "modernc.org/sqlite"
)

// ActivityRecord represents a single tracked window interval.
type ActivityRecord struct {
	ID        int64  `json:"id"`
	AppID     string `json:"app_id"`
	Title     string `json:"title"`
	StartTime int64  `json:"start_time"` // unix timestamp (seconds)
	EndTime   int64  `json:"end_time"`   // unix timestamp (seconds)
	DurationS int64  `json:"duration_s"` // duration in seconds
}

// AppSummary represents aggregated duration per application.
type AppSummary struct {
	AppID     string `json:"app_id"`
	DurationS int64  `json:"duration_s"`
}

// TitleSummary represents aggregated duration per title within an app.
type TitleSummary struct {
	Title     string `json:"title"`
	DurationS int64  `json:"duration_s"`
}

// AppTitleSummary represents aggregated duration per title across all apps.
type AppTitleSummary struct {
	AppID     string `json:"app_id"`
	Title     string `json:"title"`
	DurationS int64  `json:"duration_s"`
}

// DailySummary represents total duration aggregated per calendar day.
type DailySummary struct {
	Date      string `json:"date"` // formatted "YYYY-MM-DD"
	DurationS int64  `json:"duration_s"`
}

// MediaRecord represents a tracked audio/media playback interval.
type MediaRecord struct {
	ID        int64  `json:"id"`
	PlayerID  string `json:"player_id"`
	Category  string `json:"category"`
	Title     string `json:"title"`
	StartTime int64  `json:"start_time"`
	EndTime   int64  `json:"end_time"`
	DurationS int64  `json:"duration_s"`
}

// RawMediaRecord represents an uncategorised media playback session.
type RawMediaRecord struct {
	ID        int64  `json:"id"`
	PlayerID  string `json:"player_id"`
	Title     string `json:"title"`
	URL       string `json:"url"`
	StartTime int64  `json:"start_time"`
	EndTime   int64  `json:"end_time"`
	DurationS int64  `json:"duration_s"`
}

// MediaSummary represents aggregated duration per media category and player.
type MediaSummary struct {
	Category  string `json:"category"`
	PlayerID  string `json:"player_id"`
	Title     string `json:"title"`
	DurationS int64  `json:"duration_s"`
}

// DB wraps SQLite database operations.
type DB struct {
	db *sql.DB
}

// GetDefaultDBPath returns the standard XDG path for utrack.db or falls back gracefully.
func GetDefaultDBPath() (string, error) {
	if override := os.Getenv("UTRACK_DB"); override != "" {
		return override, nil
	}

	dataHome := os.Getenv("XDG_DATA_HOME")
	if dataHome == "" {
		home, err := os.UserHomeDir()
		if err == nil {
			dataHome = filepath.Join(home, ".local", "share")
		}
	}

	if dataHome != "" {
		dir := filepath.Join(dataHome, "utrack")
		if err := os.MkdirAll(dir, 0755); err == nil {
			return filepath.Join(dir, "utrack.db"), nil
		}
	}

	// Fallback to local directory if XDG is not writable
	return "utrack.db", nil
}

// Open initialises or connects to SQLite with WAL mode enabled.
func Open(path string) (*DB, error) {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return nil, fmt.Errorf("create db dir %s: %w", dir, err)
	}

	dsn := fmt.Sprintf("%s?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)", path)
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite db: %w", err)
	}

	// Single writer / connection pool settings
	db.SetMaxOpenConns(5)
	db.SetMaxIdleConns(5)

	if err := initSchema(db); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("init schema: %w", err)
	}

	return &DB{db: db}, nil
}

// OpenReadOnly opens an existing database without running schema setup.
func OpenReadOnly(path string) (*DB, error) {
	if _, err := os.Stat(path); err != nil {
		return nil, fmt.Errorf("stat db %s: %w", path, err)
	}
	dsn := "file:" + path + "?mode=ro&_pragma=busy_timeout(5000)&_pragma=query_only(1)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite db read-only: %w", err)
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	if err := db.Ping(); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("ping sqlite db read-only: %w", err)
	}
	return &DB{db: db}, nil
}

func initSchema(db *sql.DB) error {
	schema := `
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
	`
	_, err := db.Exec(schema)
	return err
}

// TruncateActivities deletes all tracked activity records and vacuums the database.
func (d *DB) TruncateActivities() error {
	_, err := d.db.Exec("DELETE FROM activities; DELETE FROM media_sessions; VACUUM;")
	if err != nil {
		return fmt.Errorf("truncate activities: %w", err)
	}
	return nil
}

// Close closes the database connection.
func (d *DB) Close() error {
	if d.db != nil {
		return d.db.Close()
	}
	return nil
}

// InsertActivity records a completed activity interval.
func (d *DB) InsertActivity(appID, title string, start, end time.Time) error {
	dur := int64(end.Sub(start).Seconds())
	if dur <= 0 {
		return nil // skip 0-second micro-blips
	}

	query := `INSERT INTO activities (app_id, title, start_time, end_time, duration_s) VALUES (?, ?, ?, ?, ?)`
	_, err := d.db.Exec(query, appID, title, start.Unix(), end.Unix(), dur)
	if err != nil {
		return fmt.Errorf("insert activity (%s, %s): %w", appID, title, err)
	}
	return nil
}

// InsertMedia records a completed audio/media playback interval.
func (d *DB) InsertMedia(playerID, title, url string, start, end time.Time) error {
	dur := int64(end.Sub(start).Seconds())
	if dur <= 0 {
		return nil
	}

	query := `INSERT INTO media_sessions (player_id, title, url, start_time, end_time, duration_s) VALUES (?, ?, ?, ?, ?, ?)`
	_, err := d.db.Exec(query, playerID, title, url, start.Unix(), end.Unix(), dur)
	if err != nil {
		return fmt.Errorf("insert media session (%s, %s): %w", playerID, title, err)
	}
	return nil
}

// GetSummary returns total duration per app overlapping the given range.
// Intervals crossing either boundary are clipped instead of dropped.
func (d *DB) GetSummary(fromUnix, toUnix int64) ([]AppSummary, error) {
	query := `
		SELECT app_id, SUM(MAX(0, MIN(end_time, ?) - MAX(start_time, ?))) AS total_s
		FROM activities
		WHERE start_time < ? AND end_time > ?
		GROUP BY app_id
		HAVING total_s > 0
		ORDER BY total_s DESC
	`
	rows, err := d.db.Query(query, toUnix, fromUnix, toUnix, fromUnix)
	if err != nil {
		return nil, fmt.Errorf("query summary: %w", err)
	}
	defer rows.Close()

	var list []AppSummary
	for rows.Next() {
		var s AppSummary
		if err := rows.Scan(&s.AppID, &s.DurationS); err != nil {
			return nil, err
		}
		list = append(list, s)
	}
	return list, rows.Err()
}

// GetAppTitles returns aggregated duration per title for a specific app.
// Intervals crossing either boundary are clipped instead of dropped.
func (d *DB) GetAppTitles(appID string, fromUnix, toUnix int64) ([]TitleSummary, error) {
	query := `
		SELECT title, SUM(MAX(0, MIN(end_time, ?) - MAX(start_time, ?))) AS total_s
		FROM activities
		WHERE app_id = ? AND start_time < ? AND end_time > ?
		GROUP BY title
		HAVING total_s > 0
		ORDER BY total_s DESC
	`
	rows, err := d.db.Query(query, toUnix, fromUnix, appID, toUnix, fromUnix)
	if err != nil {
		return nil, fmt.Errorf("query app titles: %w", err)
	}
	defer rows.Close()

	var list []TitleSummary
	for rows.Next() {
		var s TitleSummary
		if err := rows.Scan(&s.Title, &s.DurationS); err != nil {
			return nil, err
		}
		list = append(list, s)
	}
	return list, rows.Err()
}

// GetTitleSummary returns the longest titles across all apps in a range.
// A non-positive limit means no limit.
func (d *DB) GetTitleSummary(fromUnix, toUnix int64, limit int) ([]AppTitleSummary, error) {
	if limit <= 0 {
		limit = -1
	}
	query := `
		SELECT app_id, title, SUM(MAX(0, MIN(end_time, ?) - MAX(start_time, ?))) AS total_s
		FROM activities
		WHERE start_time < ? AND end_time > ?
		GROUP BY app_id, title
		HAVING total_s > 0
		ORDER BY total_s DESC
		LIMIT ?
	`
	rows, err := d.db.Query(query, toUnix, fromUnix, toUnix, fromUnix, limit)
	if err != nil {
		return nil, fmt.Errorf("query title summary: %w", err)
	}
	defer rows.Close()

	var list []AppTitleSummary
	for rows.Next() {
		var s AppTitleSummary
		if err := rows.Scan(&s.AppID, &s.Title, &s.DurationS); err != nil {
			return nil, err
		}
		list = append(list, s)
	}
	return list, rows.Err()
}

// TimeBounds represents the earliest and latest timestamp of recorded activities.
type TimeBounds struct {
	MinTime int64 `json:"min_time"`
	MaxTime int64 `json:"max_time"`
}

// GetTimeBounds returns the earliest start_time and latest end_time in activities.
func (d *DB) GetTimeBounds() (TimeBounds, error) {
	var bounds TimeBounds
	row := d.db.QueryRow("SELECT COALESCE(MIN(start_time), 0), COALESCE(MAX(end_time), 0) FROM activities")
	err := row.Scan(&bounds.MinTime, &bounds.MaxTime)
	return bounds, err
}

// GetDailyTotals returns exact per-day durations for a range. Intervals are
// split at local midnights, so a session crossing midnight contributes to both
// days and DST transitions are handled by AddDate rather than +86400.
func (d *DB) GetDailyTotals(fromUnix, toUnix int64) ([]DailySummary, error) {
	query := `
		SELECT start_time, end_time
		FROM activities
		WHERE start_time < ? AND end_time > ?
		ORDER BY start_time ASC
	`
	rows, err := d.db.Query(query, toUnix, fromUnix)
	if err != nil {
		return nil, fmt.Errorf("query daily totals: %w", err)
	}
	defer rows.Close()

	totals := make(map[string]int64)
	for rows.Next() {
		var start, end int64
		if err := rows.Scan(&start, &end); err != nil {
			return nil, err
		}
		if start < fromUnix {
			start = fromUnix
		}
		if end > toUnix {
			end = toUnix
		}
		if end <= start {
			continue
		}
		cur := time.Unix(start, 0).In(time.Local)
		endT := time.Unix(end, 0).In(time.Local)
		for cur.Before(endT) {
			next := time.Date(cur.Year(), cur.Month(), cur.Day()+1, 0, 0, 0, 0, time.Local)
			segEnd := endT
			if next.Before(segEnd) {
				segEnd = next
			}
			totals[cur.Format("2006-01-02")] += int64(segEnd.Sub(cur).Seconds())
			cur = segEnd
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	days := make([]string, 0, len(totals))
	for day := range totals {
		days = append(days, day)
	}
	sort.Strings(days)

	list := make([]DailySummary, 0, len(days))
	for _, day := range days {
		list = append(list, DailySummary{Date: day, DurationS: totals[day]})
	}
	return list, nil
}

// GetDailyBreakdown returns aggregated durations grouped by local day.
func (d *DB) GetDailyBreakdown(fromUnix, toUnix int64) ([]DailySummary, error) {
	return d.GetDailyTotals(fromUnix, toUnix)
}

// GetTimeline returns chronological activities overlapping the given range.
func (d *DB) GetTimeline(fromUnix, toUnix int64, limit int) ([]ActivityRecord, error) {
	if limit <= 0 || limit > 5000 {
		limit = 1000
	}
	query := `
		SELECT id, app_id, title, start_time, end_time, duration_s
		FROM activities
		WHERE start_time < ? AND end_time > ?
		ORDER BY start_time ASC
		LIMIT ?
	`
	rows, err := d.db.Query(query, toUnix, fromUnix, limit)
	if err != nil {
		return nil, fmt.Errorf("query timeline: %w", err)
	}
	defer rows.Close()

	var list []ActivityRecord
	for rows.Next() {
		var r ActivityRecord
		if err := rows.Scan(&r.ID, &r.AppID, &r.Title, &r.StartTime, &r.EndTime, &r.DurationS); err != nil {
			return nil, err
		}
		list = append(list, r)
	}
	return list, rows.Err()
}

// GetTimelineAll returns every activity overlapping the given range.
func (d *DB) GetTimelineAll(fromUnix, toUnix int64) ([]ActivityRecord, error) {
	query := `
		SELECT id, app_id, title, start_time, end_time, duration_s
		FROM activities
		WHERE start_time < ? AND end_time > ?
		ORDER BY start_time ASC
	`
	rows, err := d.db.Query(query, toUnix, fromUnix)
	if err != nil {
		return nil, fmt.Errorf("query timeline: %w", err)
	}
	defer rows.Close()

	var list []ActivityRecord
	for rows.Next() {
		var r ActivityRecord
		if err := rows.Scan(&r.ID, &r.AppID, &r.Title, &r.StartTime, &r.EndTime, &r.DurationS); err != nil {
			return nil, err
		}
		list = append(list, r)
	}
	return list, rows.Err()
}

// GetRawMediaSessions returns all media sessions overlapping the given range.
func (d *DB) GetRawMediaSessions(fromUnix, toUnix int64) ([]RawMediaRecord, error) {
	query := `
		SELECT id, player_id, title, url, start_time, end_time, duration_s
		FROM media_sessions
		WHERE start_time < ? AND end_time > ?
		ORDER BY start_time ASC
	`
	rows, err := d.db.Query(query, toUnix, fromUnix)
	if err != nil {
		return nil, fmt.Errorf("query raw media sessions: %w", err)
	}
	defer rows.Close()

	var list []RawMediaRecord
	for rows.Next() {
		var r RawMediaRecord
		if err := rows.Scan(&r.ID, &r.PlayerID, &r.Title, &r.URL, &r.StartTime, &r.EndTime, &r.DurationS); err != nil {
			return nil, err
		}
		list = append(list, r)
	}
	return list, rows.Err()
}

// GetRawMediaTimeline returns chronological raw media events within the given time range.
func (d *DB) GetRawMediaTimeline(fromUnix, toUnix int64, limit int) ([]RawMediaRecord, error) {
	if limit <= 0 || limit > 5000 {
		limit = 1000
	}
	query := `
		SELECT id, player_id, title, url, start_time, end_time, duration_s
		FROM media_sessions
		WHERE start_time < ? AND end_time > ?
		ORDER BY start_time ASC
		LIMIT ?
	`
	rows, err := d.db.Query(query, toUnix, fromUnix, limit)
	if err != nil {
		return nil, fmt.Errorf("query raw media timeline: %w", err)
	}
	defer rows.Close()

	var list []RawMediaRecord
	for rows.Next() {
		var r RawMediaRecord
		if err := rows.Scan(&r.ID, &r.PlayerID, &r.Title, &r.URL, &r.StartTime, &r.EndTime, &r.DurationS); err != nil {
			return nil, err
		}
		list = append(list, r)
	}
	return list, rows.Err()
}
