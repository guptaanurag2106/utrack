package main

import (
	"flag"
	"fmt"
	"os"
	"os/signal"
	"sort"
	"strings"
	"syscall"
	"time"

	"utrack/internal/lock"
	"utrack/internal/rules"
	"utrack/internal/storage"
	"utrack/internal/tui"
)

func runStatus(args []string) {
	fs := flag.NewFlagSet("status", flag.ExitOnError)
	dateArg := fs.String("date", "today", "date: YYYY-MM-DD, today, or yesterday")
	fs.StringVar(dateArg, "d", "today", "date (shorthand)")
	detail := fs.Int("detail", 2, "detail level: 1 minimal, 2 standard, 3 full")
	fs.IntVar(detail, "l", 2, "detail level (shorthand)")
	plain := fs.Bool("plain", false, "render once and exit (no alternate screen)")
	noColor := fs.Bool("no-colour", false, "disable ANSI colour")
	fs.BoolVar(noColor, "no-color", false, "alias for --no-colour")
	ascii := fs.Bool("ascii", false, "use ASCII glyphs only")
	fs.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: utrack status [--date DATE] [--detail 1|2|3] [--plain] [--no-colour] [--ascii]")
		fs.PrintDefaults()
	}
	_ = fs.Parse(args)

	if *detail < 1 || *detail > 3 {
		fmt.Fprintln(os.Stderr, "utrack status: --detail must be 1, 2, or 3")
		os.Exit(2)
	}
	now := time.Now()
	date, err := parseStatusDate(*dateArg, now)
	if err != nil {
		fmt.Fprintf(os.Stderr, "utrack status: %v\n", err)
		os.Exit(2)
	}

	dbPath, err := storage.GetDefaultDBPath()
	if err != nil {
		fmt.Fprintf(os.Stderr, "utrack status: %v\n", err)
		os.Exit(1)
	}
	db, err := storage.OpenReadOnly(dbPath)
	if err != nil {
		db, err = storage.Open(dbPath)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "utrack status: open %s: %v\n", dbPath, err)
		os.Exit(1)
	}
	defer db.Close()

	data, err := loadStatusData(db, date, *detail, now, dbPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "utrack status: %v\n", err)
		os.Exit(1)
	}

	color := !*noColor && os.Getenv("NO_COLOR") == "" && os.Getenv("TERM") != "dumb" && tui.IsTerminal(os.Stdout)
	opts := tui.Options{Color: color, ASCII: *ascii || !utf8Locale()}
	interactive := !*plain && tui.IsTerminal(os.Stdin) && tui.IsTerminal(os.Stdout) && os.Getenv("TERM") != "dumb"
	if interactive {
		runStatusFullscreen(db, date, *detail, dbPath, opts, data)
		return
	}

	width := 100
	if w, _, ok := tui.TerminalSize(os.Stdout); ok {
		width = w
	} else if v := os.Getenv("COLUMNS"); v != "" {
		if n, err := fmt.Sscanf(v, "%d", &width); n == 0 || err != nil || width <= 0 {
			width = 100
		}
	}
	opts.Fullscreen = false
	frame := tui.Render(data, width, 0, opts)
	fmt.Print(frame.Text)
	fmt.Println()
}

func runStatusFullscreen(db *storage.DB, date time.Time, detail int, dbPath string, opts tui.Options, data tui.Data) {
	term := tui.NewTerminal(os.Stdin, os.Stdout)
	if err := term.Enter(); err != nil {
		// A terminal that cannot enter raw mode still gets a usable snapshot.
		opts.Fullscreen = false
		w, _ := term.Size()
		frame := tui.Render(data, w, 0, opts)
		fmt.Print(frame.Text)
		fmt.Println()
		return
	}
	defer term.Leave()

	width, height := term.Size()
	scroll := 0
	help := false
	followToday := sameDay(date, time.Now())
	var frame tui.Frame

	draw := func() {
		opts.Fullscreen = true
		opts.Scroll = scroll
		opts.Help = help
		data.Detail = detail
		frame = tui.Render(data, width, height, opts)
		if scroll > frame.MaxScroll {
			scroll = frame.MaxScroll
			opts.Scroll = scroll
			frame = tui.Render(data, width, height, opts)
		}
		_ = term.Write("\x1b[H" + frame.Text)
	}
	reload := func() {
		if d, err := loadStatusData(db, date, detail, time.Now(), dbPath); err == nil {
			data = d
		} else {
			data.Err = err.Error()
		}
	}

	draw()
	events := term.Events()
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGWINCH, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGQUIT)
	defer signal.Stop(sigCh)
	ticker := time.NewTicker(tui.RefreshSeconds * time.Second)
	defer ticker.Stop()

	for {
		select {
		case ev, ok := <-events:
			if !ok {
				return
			}
			switch ev.Key {
			case tui.KeyCtrlC:
				return
			case tui.KeyMouse, tui.KeyUnknown:
				continue
			case tui.KeyEsc:
				if help {
					help = false
				} else {
					return
				}
			case tui.KeyLeft:
				date = date.AddDate(0, 0, -1)
				followToday = false
				scroll, help = 0, false
				reload()
			case tui.KeyRight:
				date = date.AddDate(0, 0, 1)
				followToday = false
				scroll, help = 0, false
				reload()
			case tui.KeyUp:
				if scroll > 0 {
					scroll--
				}
			case tui.KeyDown:
				if scroll < frame.MaxScroll {
					scroll++
				}
			case tui.KeyWheelUp:
				scroll -= 3
				if scroll < 0 {
					scroll = 0
				}
			case tui.KeyWheelDown:
				scroll += 3
				if scroll > frame.MaxScroll {
					scroll = frame.MaxScroll
				}
			case tui.KeyPgUp:
				scroll -= pageSize(height)
				if scroll < 0 {
					scroll = 0
				}
			case tui.KeyPgDown:
				scroll += pageSize(height)
				if scroll > frame.MaxScroll {
					scroll = frame.MaxScroll
				}
			case tui.KeyHome:
				scroll = 0
			case tui.KeyEnd:
				scroll = frame.MaxScroll
			case tui.KeyRune:
				switch ev.Rune {
				case 'q', 'Q':
					return
				case '?':
					help = !help
				case 'h':
					date = date.AddDate(0, 0, -1)
					followToday = false
					scroll, help = 0, false
					reload()
				case 'l':
					date = date.AddDate(0, 0, 1)
					followToday = false
					scroll, help = 0, false
					reload()
				case 't':
					date = startOfDay(time.Now())
					followToday = true
					scroll, help = 0, false
					reload()
				case '+', '=':
					if detail < 3 {
						detail++
						scroll = 0
						reload()
					}
				case '-', '_':
					if detail > 1 {
						detail--
						scroll = 0
						reload()
					}
				case 'r':
					reload()
				case 'j':
					if scroll < frame.MaxScroll {
						scroll++
					}
				case 'k':
					if scroll > 0 {
						scroll--
					}
				case 'g':
					scroll = 0
				case 'G':
					scroll = frame.MaxScroll
				}
			}
			draw()
		case sig := <-sigCh:
			if sig == syscall.SIGWINCH {
				width, height = term.Size()
				if scroll > frame.MaxScroll {
					scroll = frame.MaxScroll
				}
				// Clear stale cells when the terminal grows narrower.
				_ = term.Write("\x1b[2J")
				draw()
				continue
			}
			return
		case <-ticker.C:
			if followToday {
				today := startOfDay(time.Now())
				if !sameDay(date, today) {
					date = today
					scroll = 0
				}
			}
			reload()
			draw()
		}
	}
}

func loadStatusData(db *storage.DB, date time.Time, detail int, now time.Time, dbPath string) (tui.Data, error) {
	dayStart := startOfDay(date)
	dayEnd := dayStart.AddDate(0, 0, 1)
	from, to := dayStart.Unix(), dayEnd.Unix()

	apps, err := db.GetSummary(from, to)
	if err != nil {
		return tui.Data{}, err
	}
	titles, err := db.GetTitleSummary(from, to, 500)
	if err != nil {
		return tui.Data{}, err
	}
	timeline, err := db.GetTimelineAll(from, to)
	if err != nil {
		return tui.Data{}, err
	}
	mediaRaw, err := db.GetRawMediaSessions(from, to)
	if err != nil {
		return tui.Data{}, err
	}
	daily, err := db.GetDailyTotals(0, now.Unix()+1)
	if err != nil {
		return tui.Data{}, err
	}
	allApps, err := db.GetSummary(0, now.Unix()+1)
	if err != nil {
		return tui.Data{}, err
	}
	bounds, err := db.GetTimeBounds()
	if err != nil {
		return tui.Data{}, err
	}
	cfg := rules.Load()

	day := tui.Day{
		Date:    dayStart,
		IsToday: sameDay(dayStart, now),
	}
	for _, a := range apps {
		day.Apps = append(day.Apps, tui.App{ID: a.AppID, Seconds: a.DurationS})
		day.Total += a.DurationS
	}

	type windowKey struct {
		app   string
		label string
	}
	windowTotals := make(map[windowKey]int64)
	for _, t := range titles {
		label := cfg.CategorizeTitle(t.AppID, t.Title)
		windowTotals[windowKey{t.AppID, label}] += t.DurationS
	}
	for k, secs := range windowTotals {
		day.Windows = append(day.Windows, tui.Window{AppID: k.app, Label: k.label, Seconds: secs})
	}
	sort.Slice(day.Windows, func(i, j int) bool {
		if day.Windows[i].Seconds == day.Windows[j].Seconds {
			return day.Windows[i].Label < day.Windows[j].Label
		}
		return day.Windows[i].Seconds > day.Windows[j].Seconds
	})

	for _, r := range timeline {
		start, end := r.StartTime, r.EndTime
		if start < from {
			start = from
		}
		if end > to {
			end = to
		}
		if end <= start {
			continue
		}
		e := tui.Entry{
			Start:   start,
			End:     end,
			AppID:   r.AppID,
			Title:   r.Title,
			Seconds: end - start,
		}
		day.Timeline = append(day.Timeline, e)
		if day.First == 0 || start < day.First {
			day.First = start
		}
		if end > day.Last {
			day.Last = end
		}
		distributeHours(&day, start, end)
	}
	computeFocus(&day)

	type mediaKey struct {
		category string
		label    string
	}
	mediaTotals := make(map[mediaKey]int64)
	for _, m := range mediaRaw {
		start, end := m.StartTime, m.EndTime
		if start < from {
			start = from
		}
		if end > to {
			end = to
		}
		if end <= start {
			continue
		}
		cat, label := cfg.CategorizeMedia(m.PlayerID, m.Title, m.URL)
		mediaTotals[mediaKey{cat, label}] += end - start
	}
	for k, secs := range mediaTotals {
		day.Media = append(day.Media, tui.Media{Category: k.category, Label: k.label, Seconds: secs})
		day.MediaTotal += secs
	}
	sort.Slice(day.Media, func(i, j int) bool {
		if day.Media[i].Seconds == day.Media[j].Seconds {
			return day.Media[i].Label < day.Media[j].Label
		}
		return day.Media[i].Seconds > day.Media[j].Seconds
	})
	day.HasData = day.Total > 0 || day.MediaTotal > 0

	overall := buildOverall(daily, allApps, bounds, now, dayStart)
	return tui.Data{
		Now:           now,
		Day:           day,
		Overall:       overall,
		DaemonRunning: daemonRunning(),
		DBPath:        dbPath,
		Detail:        detail,
	}, nil
}

func distributeHours(day *tui.Day, start, end int64) {
	cur := time.Unix(start, 0).In(time.Local)
	endT := time.Unix(end, 0).In(time.Local)
	for cur.Before(endT) {
		hour := cur.Hour()
		next := time.Date(cur.Year(), cur.Month(), cur.Day(), hour+1, 0, 0, 0, time.Local)
		segEnd := endT
		if next.Before(segEnd) {
			segEnd = next
		}
		day.Hours[hour] += int64(segEnd.Sub(cur).Seconds())
		cur = segEnd
	}
}

func computeFocus(day *tui.Day) {
	type block struct {
		app     string
		start   int64
		end     int64
		seconds int64
	}
	var blocks []block
	for _, e := range day.Timeline {
		if len(blocks) == 0 || blocks[len(blocks)-1].app != e.AppID || e.Start-blocks[len(blocks)-1].end > 120 {
			blocks = append(blocks, block{app: e.AppID, start: e.Start, end: e.End, seconds: e.Seconds})
			continue
		}
		b := &blocks[len(blocks)-1]
		if e.End > b.end {
			b.end = e.End
		}
		b.seconds += e.Seconds
	}
	day.Sessions = len(blocks)
	if day.Sessions > 0 {
		day.Switches = day.Sessions - 1
	}
	for _, b := range blocks {
		if b.seconds > day.Longest {
			day.Longest = b.seconds
		}
	}
	for i, secs := range day.Hours {
		if secs > day.PeakSeconds {
			day.PeakHour = i
			day.PeakSeconds = secs
		}
	}
}

func buildOverall(daily []storage.DailySummary, allApps []storage.AppSummary, bounds storage.TimeBounds, now, selected time.Time) tui.Overall {
	var out tui.Overall
	byDay := make(map[string]int64, len(daily))
	for _, d := range daily {
		out.Total += d.DurationS
		byDay[d.Date] = d.DurationS
		if d.DurationS <= 0 {
			continue
		}
		out.Days++
		if d.DurationS > out.HighestSeconds {
			out.HighestSeconds = d.DurationS
			out.HighestDate = formatDayKey(d.Date, now)
		}
	}
	if out.Days > 0 {
		out.Avg = out.Total / int64(out.Days)
	}
	if len(allApps) > 0 {
		out.TopApp = allApps[0].AppID
		out.TopAppSeconds = allApps[0].DurationS
	}
	if bounds.MinTime > 0 {
		out.FirstDate = time.Unix(bounds.MinTime, 0).In(time.Local).Format("02 Jan 2006")
	}
	for i := 1; i <= 7; i++ {
		out.SevenDayAvg += byDay[startOfDay(selected).AddDate(0, 0, -i).Format("2006-01-02")]
	}
	out.SevenDayAvg /= 7
	return out
}

func formatDayKey(key string, now time.Time) string {
	t, err := time.ParseInLocation("2006-01-02", key, now.Location())
	if err != nil {
		return key
	}
	if t.Year() == now.Year() {
		return t.Format("02 Jan")
	}
	return t.Format("02 Jan 2006")
}

func parseStatusDate(arg string, now time.Time) (time.Time, error) {
	switch strings.ToLower(strings.TrimSpace(arg)) {
	case "", "today":
		return startOfDay(now), nil
	case "yesterday":
		return startOfDay(now).AddDate(0, 0, -1), nil
	}
	t, err := time.ParseInLocation("2006-01-02", arg, now.Location())
	if err != nil {
		return time.Time{}, fmt.Errorf("invalid --date %q (use YYYY-MM-DD, today, or yesterday)", arg)
	}
	return startOfDay(t), nil
}

func startOfDay(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
}

func sameDay(a, b time.Time) bool {
	ay, am, ad := a.Date()
	by, bm, bd := b.Date()
	return ay == by && am == bm && ad == bd
}

func daemonRunning() bool {
	fl, err := lock.Acquire(getLockPath())
	if err != nil {
		return true
	}
	_ = fl.Release()
	return false
}

func pageSize(height int) int {
	if height > 8 {
		return height - 6
	}
	return 1
}

func utf8Locale() bool {
	for _, key := range []string{"LC_ALL", "LC_CTYPE", "LANG"} {
		v := strings.ToLower(os.Getenv(key))
		if v == "" {
			continue
		}
		return strings.Contains(v, "utf-8") || strings.Contains(v, "utf8")
	}
	return true
}
