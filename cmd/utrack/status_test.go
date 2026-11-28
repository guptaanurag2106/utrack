package main

import (
	"path/filepath"
	"testing"
	"time"

	"utrack/internal/storage"
)

func TestParseStatusDate(t *testing.T) {
	loc := time.FixedZone("test", 2*60*60)
	now := time.Date(2026, 11, 27, 14, 32, 0, 0, loc)

	got, err := parseStatusDate("today", now)
	if err != nil || !sameDay(got, now) {
		t.Fatalf("today = %v, %v", got, err)
	}
	got, err = parseStatusDate("yesterday", now)
	if err != nil || !sameDay(got, now.AddDate(0, 0, -1)) {
		t.Fatalf("yesterday = %v, %v", got, err)
	}
	got, err = parseStatusDate("2026-11-01", now)
	if err != nil || got.Day() != 1 || got.Month() != time.November || got.Year() != 2026 {
		t.Fatalf("explicit date = %v, %v", got, err)
	}
	if _, err := parseStatusDate("27/11/2026", now); err == nil {
		t.Fatal("expected invalid date error")
	}
}

func TestLoadStatusData(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())

	db, err := storage.Open(filepath.Join(t.TempDir(), "status.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer db.Close()

	loc := time.Local
	now := time.Date(2026, 11, 27, 14, 32, 0, 0, loc)
	base := time.Date(2026, 11, 27, 9, 0, 0, 0, loc)
	if err := db.InsertActivity("firefox", "GitHub - Mozilla Firefox", base, base.Add(90*time.Minute)); err != nil {
		t.Fatalf("insert firefox: %v", err)
	}
	if err := db.InsertActivity("foot", "nvim", base.Add(90*time.Minute), base.Add(120*time.Minute)); err != nil {
		t.Fatalf("insert foot: %v", err)
	}
	if err := db.InsertMedia("firefox", "Track", "https://youtube.com/watch?v=1", base, base.Add(30*time.Minute)); err != nil {
		t.Fatalf("insert media: %v", err)
	}

	data, err := loadStatusData(db, startOfDay(now), 2, now, "/tmp/status.db")
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if data.Day.Total != 2*3600 {
		t.Errorf("day total = %d, want 7200", data.Day.Total)
	}
	if len(data.Day.Apps) != 2 || data.Day.Apps[0].ID != "firefox" {
		t.Errorf("apps = %+v", data.Day.Apps)
	}
	if data.Day.Sessions != 2 || data.Day.Switches != 1 {
		t.Errorf("sessions/switches = %d/%d, want 2/1", data.Day.Sessions, data.Day.Switches)
	}
	if data.Day.Hours[9] != 60*60 || data.Day.Hours[10] != 60*60 {
		t.Errorf("hours 09/10 = %d/%d, want 3600/3600", data.Day.Hours[9], data.Day.Hours[10])
	}
	if data.Day.MediaTotal != 30*60 {
		t.Errorf("media total = %d, want 1800", data.Day.MediaTotal)
	}
	if data.Overall.Days != 1 || data.Overall.Total != 2*3600 {
		t.Errorf("overall = %+v", data.Overall)
	}
	if data.Overall.TopApp != "firefox" {
		t.Errorf("overall top app = %q", data.Overall.TopApp)
	}
}
