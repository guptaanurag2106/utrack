package storage_test

import (
	"path/filepath"
	"testing"
	"time"

	"utrack/internal/storage"
)

func TestRangesClipAcrossMidnight(t *testing.T) {
	db, err := storage.Open(filepath.Join(t.TempDir(), "range.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer db.Close()

	day1 := time.Date(2026, 11, 26, 0, 0, 0, 0, time.Local)
	start := day1.Add(23*time.Hour + 30*time.Minute)
	end := day1.Add(24*time.Hour + 30*time.Minute) // 00:30 next day
	if err := db.InsertActivity("firefox", "GitHub", start, end); err != nil {
		t.Fatalf("insert: %v", err)
	}

	from1, to1 := day1.Unix(), day1.AddDate(0, 0, 1).Unix()
	from2, to2 := to1, day1.AddDate(0, 0, 2).Unix()

	apps1, err := db.GetSummary(from1, to1)
	if err != nil {
		t.Fatalf("summary day1: %v", err)
	}
	if len(apps1) != 1 || apps1[0].DurationS != 1800 {
		t.Fatalf("day1 summary = %+v, want 1800s", apps1)
	}
	apps2, err := db.GetSummary(from2, to2)
	if err != nil {
		t.Fatalf("summary day2: %v", err)
	}
	if len(apps2) != 1 || apps2[0].DurationS != 1800 {
		t.Fatalf("day2 summary = %+v, want 1800s", apps2)
	}

	daily, err := db.GetDailyTotals(from1, to2)
	if err != nil {
		t.Fatalf("daily totals: %v", err)
	}
	if len(daily) != 2 {
		t.Fatalf("daily totals = %+v, want 2 days", daily)
	}
	for _, d := range daily {
		if d.DurationS != 1800 {
			t.Errorf("day %s = %d, want 1800", d.Date, d.DurationS)
		}
	}
}

func TestTitleSummaryGroupsAcrossApps(t *testing.T) {
	db, err := storage.Open(filepath.Join(t.TempDir(), "titles.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer db.Close()

	base := time.Date(2026, 11, 26, 9, 0, 0, 0, time.Local)
	rows := []struct {
		app, title string
		start, end time.Time
	}{
		{"firefox", "GitHub - Mozilla Firefox", base, base.Add(10 * time.Minute)},
		{"foot", "GitHub - nvim", base.Add(10 * time.Minute), base.Add(15 * time.Minute)},
		{"firefox", "YouTube", base.Add(15 * time.Minute), base.Add(20 * time.Minute)},
	}
	for _, r := range rows {
		if err := db.InsertActivity(r.app, r.title, r.start, r.end); err != nil {
			t.Fatalf("insert: %v", err)
		}
	}

	got, err := db.GetTitleSummary(base.Unix(), base.Add(time.Hour).Unix(), 0)
	if err != nil {
		t.Fatalf("title summary: %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("got %d title groups, want 3: %+v", len(got), got)
	}
	if got[0].Title != "GitHub - Mozilla Firefox" || got[0].DurationS != 600 {
		t.Errorf("top title = %+v, want firefox GitHub 600s", got[0])
	}
}

func TestOpenReadOnly(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ro.db")
	db, err := storage.Open(path)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	now := time.Now()
	if err := db.InsertActivity("foot", "shell", now.Add(-time.Minute), now); err != nil {
		t.Fatalf("insert: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}

	ro, err := storage.OpenReadOnly(path)
	if err != nil {
		t.Fatalf("open read-only: %v", err)
	}
	defer ro.Close()
	got, err := ro.GetSummary(now.Add(-time.Hour).Unix(), now.Add(time.Minute).Unix())
	if err != nil {
		t.Fatalf("summary: %v", err)
	}
	if len(got) != 1 || got[0].AppID != "foot" {
		t.Fatalf("read-only summary = %+v", got)
	}
}
