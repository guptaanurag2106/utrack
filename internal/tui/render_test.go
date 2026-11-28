package tui

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func sampleData() Data {
	date := time.Date(2026, 11, 27, 0, 0, 0, 0, time.Local)
	now := date.Add(14*time.Hour + 32*time.Minute)
	d := Data{
		Now:           now,
		DaemonRunning: true,
		DBPath:        "/home/user/.local/share/utrack/utrack.db",
		Detail:        2,
		Day: Day{
			Date:        date,
			IsToday:     true,
			Total:       6*3600 + 42*60,
			MediaTotal:  1*3600 + 22*60,
			Sessions:    14,
			Switches:    27,
			Longest:     1*3600 + 12*60,
			PeakHour:    14,
			PeakSeconds: 48 * 60,
			HasData:     true,
			Apps: []App{
				{ID: "firefox", Seconds: 2*3600 + 10*60},
				{ID: "foot", Seconds: 1*3600 + 48*60},
				{ID: "dev.zed.Zed", Seconds: 1*3600 + 5*60},
				{ID: "nemo", Seconds: 45 * 60},
				{ID: "zathura", Seconds: 30 * 60},
			},
			Windows: []Window{
				{AppID: "firefox", Label: "GitHub", Seconds: 1*3600 + 12*60},
				{AppID: "firefox", Label: "YouTube", Seconds: 48 * 60},
				{AppID: "foot", Label: "nvim", Seconds: 42 * 60},
			},
			Media: []Media{
				{Category: "Music", Label: "YouTube Music", Seconds: 54 * 60},
				{Category: "Video", Label: "YouTube", Seconds: 28 * 60},
			},
		},
		Overall: Overall{
			Days:           23,
			Total:          189*3600 + 12*60,
			Avg:            8*3600 + 13*60,
			HighestDate:    "15 Nov",
			HighestSeconds: 11*3600 + 4*60,
			TopApp:         "firefox",
			TopAppSeconds:  79*3600 + 30*60,
			SevenDayAvg:    7*3600 + 58*60,
			FirstDate:      "31 Oct 2026",
		},
	}
	for i := range d.Day.Hours {
		d.Day.Hours[i] = int64((i*37)%180) * 60
	}
	start := date.Add(9*time.Hour + 12*time.Minute)
	for i := 0; i < 40; i++ {
		s := start.Add(time.Duration(i) * 7 * time.Minute)
		d.Day.Timeline = append(d.Day.Timeline, Entry{
			Start:   s.Unix(),
			End:     s.Add(6 * time.Minute).Unix(),
			AppID:   "firefox",
			Title:   fmt.Sprintf("GitHub pull request %d — Mozilla Firefox", i),
			Seconds: 6 * 60,
		})
	}
	return d
}

func TestRenderFullscreenContainsSectionsAndFits(t *testing.T) {
	d := sampleData()
	d.Detail = 3
	frame := Render(d, 100, 30, Options{Fullscreen: true})
	if frame.MaxScroll == 0 {
		t.Fatal("expected a scrollable detail-3 timeline")
	}
	for _, want := range []string{
		"ACTIVE", "TOP APP", "SESSIONS", "PEAK HOUR", "TOP APPS",
		"TOP WINDOWS", "OVERALL", "HIGHEST 11h04m", "TOP APP firefox",
		"MEDIA", "TIMELINE", "HOURS 00h", "23h", "daemon running",
		"auto 60s", "q quit",
	} {
		if !strings.Contains(frame.Text, want) {
			t.Errorf("render missing %q", want)
		}
	}
	for _, bad := range []string{"STREAK", "BEST", "FOCUS", "blocks"} {
		if strings.Contains(frame.Text, bad) {
			t.Errorf("render still contains old label %q", bad)
		}
	}
	if strings.Contains(frame.Text, "\x1b[") {
		t.Error("colour-disabled render contains ANSI escapes")
	}
	assertLinesFit(t, frame.Text, 100, "\r\n")
}

func TestRenderNarrowAndPlain(t *testing.T) {
	d := sampleData()
	frame := Render(d, 40, 0, Options{Fullscreen: false, Color: false})
	if frame.MaxScroll != 0 {
		t.Errorf("plain frame MaxScroll = %d, want 0", frame.MaxScroll)
	}
	if !strings.Contains(frame.Text, "ACTIVE") {
		t.Error("narrow render missing ACTIVE")
	}
	if !strings.Contains(frame.Text, "utrack status · detail 2") {
		t.Errorf("plain footer missing snapshot label:\n%s", frame.Text)
	}
	for _, bad := range []string{"daemon", "as of", d.Now.Format("15:04:05")} {
		if strings.Contains(frame.Text, bad) {
			t.Errorf("plain render should not contain %q", bad)
		}
	}
	assertLinesFit(t, frame.Text, 40, "\n")
}

func TestRenderASCIIOnly(t *testing.T) {
	d := sampleData()
	frame := Render(d, 80, 24, Options{Fullscreen: true, ASCII: true})
	if strings.ContainsAny(frame.Text, "─│┌┐└┘█░●○…·—←→") {
		t.Errorf("ASCII render still contains Unicode glyphs:\n%s", frame.Text)
	}
	assertLinesFit(t, frame.Text, 80, "\r\n")
}

func TestRenderEmptyDay(t *testing.T) {
	d := Data{
		Now:    time.Date(2026, 11, 27, 12, 0, 0, 0, time.Local),
		Detail: 2,
		Day:    Day{Date: time.Date(2026, 11, 27, 0, 0, 0, 0, time.Local)},
	}
	frame := Render(d, 80, 24, Options{Fullscreen: true})
	for _, want := range []string{"No activity recorded", "No history yet", "No playback"} {
		if !strings.Contains(frame.Text, want) {
			t.Errorf("empty render missing %q", want)
		}
	}
}

func TestRenderScrollChangesViewport(t *testing.T) {
	d := sampleData()
	d.Detail = 3
	top := Render(d, 100, 20, Options{Fullscreen: true, Scroll: 0})
	bottom := Render(d, 100, 20, Options{Fullscreen: true, Scroll: top.MaxScroll})
	if top.Text == bottom.Text {
		t.Fatal("scrolling did not change the rendered viewport")
	}
	if !strings.Contains(bottom.Text, "q quit") {
		t.Error("footer should stay pinned while scrolling")
	}
}

func TestRenderReloadErrorFooter(t *testing.T) {
	d := sampleData()
	d.Err = "database is locked"
	frame := Render(d, 100, 24, Options{Fullscreen: true})
	for _, want := range []string{"refresh failed", "database is locked"} {
		if !strings.Contains(frame.Text, want) {
			t.Errorf("error footer missing %q", want)
		}
	}
	assertLinesFit(t, frame.Text, 100, "\r\n")
}

func TestRenderHelpOverlay(t *testing.T) {
	d := sampleData()
	d.Detail = 3
	frame := Render(d, 100, 30, Options{Fullscreen: true, Help: true})
	for _, want := range []string{"HELP", "quit", "DB", "sessions", "peak hour", "highest", "hours"} {
		if !strings.Contains(frame.Text, want) {
			t.Errorf("help overlay missing %q", want)
		}
	}
}

func TestRenderHeaderShowsTimeOnce(t *testing.T) {
	d := sampleData()
	frame := Render(d, 100, 30, Options{Fullscreen: true})
	stamp := d.Now.Format("15:04:05")
	if got := strings.Count(frame.Text, stamp); got != 1 {
		t.Fatalf("header timestamp appears %d times, want 1:\n%s", got, frame.Text)
	}
}

func TestRenderPlainHasNoLiveStatus(t *testing.T) {
	d := sampleData()
	frame := Render(d, 100, 0, Options{Fullscreen: false})
	for _, bad := range []string{"daemon", "as of", d.Now.Format("15:04:05")} {
		if strings.Contains(frame.Text, bad) {
			t.Errorf("plain render should not contain %q", bad)
		}
	}
}

func TestRenderWideTitleDoesNotOverflow(t *testing.T) {
	d := sampleData()
	d.Day.Timeline = []Entry{{
		Start:   d.Day.Date.Add(10 * time.Hour).Unix(),
		End:     d.Day.Date.Add(10*time.Hour + 5*time.Minute).Unix(),
		AppID:   "firefox",
		Title:   "日本語のタイトルととても長い説明 — Mozilla Firefox",
		Seconds: 5 * 60,
	}}
	frame := Render(d, 60, 0, Options{Fullscreen: false})
	assertLinesFit(t, frame.Text, 60, "\n")
}

func TestSparkLineDistinguishesZeroHours(t *testing.T) {
	d := sampleData()
	for i := range d.Day.Hours {
		d.Day.Hours[i] = 0
	}
	d.Day.Hours[3] = 10 * 60
	l := sparkLine(d, 80, UnicodeGlyphs)
	if !strings.HasPrefix(l[0].text, "HOURS 00h ") {
		t.Errorf("sparkline should label the 24-hour strip: %q", l[0].text)
	}
	if !strings.Contains(l[0].text, " 23h") {
		t.Errorf("sparkline should end at 23h: %q", l[0].text)
	}
	if !strings.ContainsRune(l[0].text, UnicodeGlyphs.BarEmpty) {
		t.Errorf("zero hours should render as empty bars: %q", l[0].text)
	}
	if !strings.ContainsRune(l[0].text, UnicodeGlyphs.Spark[len(UnicodeGlyphs.Spark)-1]) {
		t.Errorf("peak hour should render as a full bar: %q", l[0].text)
	}
}

func TestClockRangeFullDay(t *testing.T) {
	day := time.Date(2026, 11, 15, 0, 0, 0, 0, time.Local)
	got := clockRange(day.Unix(), day.AddDate(0, 0, 1).Unix(), day)
	if got != "00:00-24:00" {
		t.Fatalf("clockRange = %q, want 00:00-24:00", got)
	}
	got = clockRange(day.Add(9*time.Hour).Unix(), day.Add(17*time.Hour).Unix(), day)
	if got != "09:00-17:00" {
		t.Fatalf("clockRange = %q, want 09:00-17:00", got)
	}
}

func TestTruncateUsesDisplayWidth(t *testing.T) {
	if got := Truncate("日本語", 4); StringWidth(got) > 4 {
		t.Fatalf("Truncate width = %d, want <= 4 (%q)", StringWidth(got), got)
	}
	if got := PadLeft("日本", 6); StringWidth(got) != 6 {
		t.Fatalf("PadLeft width = %d, want 6", StringWidth(got))
	}
}

func assertLinesFit(t *testing.T, text string, width int, eol string) {
	t.Helper()
	for i, line := range strings.Split(text, eol) {
		if w := StringWidth(line); w > width {
			t.Errorf("line %d width = %d, want <= %d: %q", i, w, width, line)
		}
	}
}
