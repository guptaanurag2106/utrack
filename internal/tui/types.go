package tui

import "time"

// RefreshSeconds is how often the fullscreen dashboard reloads its data.
const RefreshSeconds = 60

// App is one application's active time for the selected day.
type App struct {
	ID      string
	Seconds int64
}

// Window is one categorised title (rule label) within an application.
type Window struct {
	AppID   string
	Label   string
	Seconds int64
}

// Media is one categorised media label for the selected day.
type Media struct {
	Category string
	Label    string
	Seconds  int64
}

// Entry is one clipped activity interval in the selected day's timeline.
type Entry struct {
	Start   int64
	End     int64
	AppID   string
	Title   string
	Seconds int64
}

// Day is everything the TUI needs for the selected date.
type Day struct {
	Date        time.Time
	IsToday     bool
	Total       int64
	Apps        []App
	Windows     []Window
	Media       []Media
	MediaTotal  int64
	Timeline    []Entry
	Hours       [24]int64
	Sessions    int
	Switches    int
	Longest     int64
	PeakHour    int
	PeakSeconds int64
	First       int64
	Last        int64
	HasData     bool
}

// Overall is the compact all-time panel.
type Overall struct {
	Days           int
	Total          int64
	Avg            int64
	HighestDate    string
	HighestSeconds int64
	TopApp         string
	TopAppSeconds  int64
	SevenDayAvg    int64
	FirstDate      string
}

// Data is the complete render model.
type Data struct {
	Now           time.Time
	Day           Day
	Overall       Overall
	DaemonRunning bool
	DBPath        string
	Detail        int
	Err           string
}

// Options controls presentation and terminal-specific behaviour.
type Options struct {
	Color      bool
	ASCII      bool
	Fullscreen bool
	Scroll     int
	Help       bool
}

// Frame is one rendered screen plus the maximum valid scroll offset.
type Frame struct {
	Text      string
	MaxScroll int
	Height    int
}
