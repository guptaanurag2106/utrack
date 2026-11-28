package tui

import (
	"fmt"
	"strings"
	"time"
)

var (
	stDefault = Style{}
	stText    = Style{FG: 252}
	stMuted   = Style{FG: 250}
	stBorder  = Style{FG: 240}
	stAccent  = Style{FG: 110, Bold: true}
	stGreen   = Style{FG: 108, Bold: true}
	stRed     = Style{FG: 131, Bold: true}
	stYellow  = Style{FG: 179}
)

var appPalette = []uint8{110, 108, 179, 139, 109, 173, 137, 175}

type segment struct {
	text  string
	style Style
}

type line []segment

func (l line) width() int {
	w := 0
	for _, s := range l {
		w += StringWidth(s.text)
	}
	return w
}

type section struct {
	h    int
	draw func(c *Canvas, x, y, w int)
}

// Render lays out and serialises one frame. height <= 0 means "natural height"
// and is used by --plain; a positive height is a fixed fullscreen viewport.
func Render(d Data, width, height int, opts Options) Frame {
	if width <= 0 {
		width = 80
	}
	if width < 20 {
		width = 20
	}
	if d.Detail < 1 {
		d.Detail = 1
	}
	if d.Detail > 3 {
		d.Detail = 3
	}

	g := UnicodeGlyphs
	if opts.ASCII {
		g = ASCIIGlyphs
	}

	headerH, footerH := 2, 2
	if height > 0 && height < 12 {
		headerH, footerH = 1, 1
	}

	twoCol := width >= 92
	leftW, rightW, sepW := width, 0, 0
	if twoCol {
		leftW = (width - 3) * 62 / 100
		rightW = width - 3 - leftW
		if rightW < 24 || leftW < 30 {
			twoCol = false
			leftW, rightW = width, 0
		} else {
			sepW = 3
		}
	}

	compact := height > 0 && height < 24
	maxApps := 5
	maxWindows := 0
	if d.Detail >= 2 {
		maxApps, maxWindows = 6, 5
	}
	if d.Detail >= 3 {
		maxApps, maxWindows = 12, 10
	}
	if compact {
		if maxApps > 4 {
			maxApps = 4
		}
		if maxWindows > 3 {
			maxWindows = 3
		}
	}

	hero := heroSection(d, leftW, g, d.Detail >= 2)
	apps := appsSection(d, leftW, g, maxApps)
	overall := overallSection(d, leftW, g, d.Detail)
	windows := windowsSection(d, leftW, g, maxWindows)
	media := mediaSection(d, leftW, g, d.Detail)
	timeline := timelineSection(d, leftW, g, d.Detail, opts.Fullscreen)

	var left, right []section
	if twoCol {
		overall = overallSection(d, rightW, g, d.Detail)
		media = mediaSection(d, rightW, g, d.Detail)
		left = []section{hero, apps}
		right = []section{overall}
		if d.Detail >= 2 {
			left = append(left, windows, timeline)
			right = append(right, media)
		}
	} else {
		left = []section{hero, apps, overall}
		if d.Detail >= 2 {
			left = append(left, windows, media, timeline)
		}
	}

	bodyH := sectionsHeight(left)
	if twoCol {
		if rh := sectionsHeight(right); rh > bodyH {
			bodyH = rh
		}
	}

	totalH := headerH + bodyH + footerH
	bodyViewH := bodyH
	maxScroll := 0
	if height > 0 {
		totalH = height
		bodyViewH = height - headerH - footerH
		if bodyViewH < 1 {
			bodyViewH = 1
		}
		if bodyH > bodyViewH {
			maxScroll = bodyH - bodyViewH
		}
	}
	scroll := opts.Scroll
	if scroll < 0 {
		scroll = 0
	}
	if scroll > maxScroll {
		scroll = maxScroll
	}

	c := NewCanvas(width, totalH)
	drawHeader(c, d, width, headerH, g, opts.Fullscreen)
	bodyTop := headerH

	c.SetClip(0, bodyTop, width, bodyViewH)
	if twoCol {
		drawSections(c, left, 0, bodyTop-scroll, leftW, 1)
		drawSections(c, right, leftW+sepW, bodyTop-scroll, rightW, 1)
		c.VLine(leftW+1, bodyTop, bodyViewH, g.V, stBorder)
	} else {
		drawSections(c, left, 0, bodyTop-scroll, width, 1)
	}
	c.ClearClip()

	drawFooter(c, d, width, totalH, footerH, g, opts, maxScroll)
	if opts.Help {
		drawHelp(c, d, width, bodyTop, bodyViewH, g)
	}

	text := c.Render(opts.Color, opts.Fullscreen)
	if opts.ASCII {
		text = asciiReplacer.Replace(text)
	}
	return Frame{
		Text:      text,
		MaxScroll: maxScroll,
		Height:    totalH,
	}
}

var asciiReplacer = strings.NewReplacer(
	"…", "~",
	"·", "-",
	"—", "-",
	"←", "<",
	"→", ">",
)

func sectionsHeight(secs []section) int {
	if len(secs) == 0 {
		return 0
	}
	h := 0
	for i, s := range secs {
		if i > 0 {
			h++
		}
		h += s.h
	}
	return h
}

func drawSections(c *Canvas, secs []section, x, y, w, gap int) {
	for i, s := range secs {
		if i > 0 {
			y += gap
		}
		s.draw(c, x, y, w)
		y += s.h
	}
}

func drawLine(c *Canvas, x, y, w int, l line) {
	cx := x
	for _, seg := range l {
		if cx >= x+w {
			break
		}
		text := Truncate(seg.text, x+w-cx)
		cx = c.Text(cx, y, text, seg.style)
		if StringWidth(text) < StringWidth(seg.text) {
			break
		}
	}
}

func drawSectionHeader(c *Canvas, x, y, w int, title, right string, g Glyphs) {
	t := " " + strings.ToUpper(title) + " "
	c.Text(x, y, Truncate(t, w), stAccent)
	used := StringWidth(t)
	end := w
	if right != "" {
		rw := StringWidth(right)
		if used+rw+2 <= w {
			c.Text(x+w-rw, y, right, stMuted)
			end = w - rw - 1
		}
	}
	if used < end {
		c.HLine(x+used, y, end-used, g.H, stBorder)
	}
}

func heroSection(d Data, width int, g Glyphs, showSpark bool) section {
	lines := heroLines(d, width, g, showSpark)
	return section{
		h: len(lines),
		draw: func(c *Canvas, x, y, w int) {
			for i, l := range lines {
				drawLine(c, x, y+i, w, l)
			}
		},
	}
}

func heroLines(d Data, width int, g Glyphs, showSpark bool) []line {
	active := line{{"ACTIVE ", stMuted}, {fmtDur(d.Day.Total), stGreen}}
	top := line{{"TOP APP ", stMuted}}
	if len(d.Day.Apps) > 0 {
		a := d.Day.Apps[0]
		top = append(top, segment{appName(a.ID), stAccent}, segment{" " + fmtDur(a.Seconds), stText})
		if d.Day.Total > 0 {
			top = append(top, segment{" " + pct(a.Seconds, d.Day.Total), stMuted})
		}
	} else {
		top = append(top, segment{"—", stMuted})
	}
	peak := line{{"PEAK HOUR ", stMuted}}
	if d.Day.PeakSeconds > 0 {
		peak = append(peak, segment{fmt.Sprintf("%02d:00", d.Day.PeakHour), stAccent}, segment{" " + fmtDur(d.Day.PeakSeconds), stText})
	} else {
		peak = append(peak, segment{"—", stMuted})
	}
	media := line{{"MEDIA ", stMuted}}
	if d.Day.MediaTotal > 0 {
		media = append(media, segment{fmtDur(d.Day.MediaTotal), stAccent})
	} else {
		media = append(media, segment{"—", stMuted})
	}

	focus := line{{"SESSIONS ", stMuted}}
	if d.Day.Total > 0 {
		focus = append(focus,
			segment{fmt.Sprintf("%d", d.Day.Sessions), stText},
			segment{" · longest ", stMuted},
			segment{fmtDur(d.Day.Longest), stText},
			segment{" · ", stMuted},
			segment{fmt.Sprintf("%d switches", d.Day.Switches), stText},
		)
		if d.Day.First > 0 && d.Day.Last > 0 {
			extra := line{
				{" · ", stMuted},
				{clockRange(d.Day.First, d.Day.Last, d.Day.Date), stMuted},
			}
			if focus.width()+extra.width() <= width {
				focus = append(focus, extra...)
			}
		}
	} else {
		msg := "no activity"
		if d.Day.IsToday {
			msg = "no activity yet"
		}
		focus = append(focus, segment{msg, stMuted})
	}

	var lines []line
	join := func(items ...line) line {
		out := line{}
		for i, it := range items {
			if i > 0 {
				out = append(out, segment{"   ", stDefault})
			}
			out = append(out, it...)
		}
		return out
	}
	fits := func(l line) bool { return l.width() <= width }

	if width >= 90 && fits(join(active, top, peak, media)) {
		lines = append(lines, join(active, top, peak, media))
	} else if width >= 48 && fits(join(active, top)) {
		lines = append(lines, join(active, top))
		if fits(join(peak, media)) {
			lines = append(lines, join(peak, media))
		} else {
			lines = append(lines, peak, media)
		}
	} else {
		lines = append(lines, active, top, peak, media)
	}
	lines = append(lines, focus)
	if showSpark && width >= 40 {
		lines = append(lines, sparkLine(d, width, g))
	}
	return lines
}

func sparkLine(d Data, width int, g Glyphs) line {
	var max int64
	for _, v := range d.Day.Hours {
		if v > max {
			max = v
		}
	}
	var b strings.Builder
	b.WriteString("HOURS 00h ")
	for _, v := range d.Day.Hours {
		if v == 0 {
			b.WriteRune(g.BarEmpty)
			continue
		}
		level := int((v*int64(len(g.Spark)) + max - 1) / max)
		if level < 1 {
			level = 1
		}
		if level > len(g.Spark) {
			level = len(g.Spark)
		}
		b.WriteRune(g.Spark[level-1])
	}
	b.WriteString(" 23h")
	if width >= 72 && d.Day.PeakSeconds > 0 {
		b.WriteString(fmt.Sprintf("   peak %02d:00", d.Day.PeakHour))
	}
	return line{{b.String(), stAccent}}
}

func appsSection(d Data, width int, g Glyphs, max int) section {
	n := len(d.Day.Apps)
	shown := n
	if shown > max {
		shown = max
	}
	h := 1 + shown
	if shown == 0 {
		h = 2
	}
	if n > shown {
		h++
	}
	return section{
		h: h,
		draw: func(c *Canvas, x, y, w int) {
			right := ""
			if n > 0 && w >= 54 {
				right = fmt.Sprintf("%d apps", n)
			}
			drawSectionHeader(c, x, y, w, "TOP APPS", right, g)
			if shown == 0 {
				c.Text(x+1, y+1, "No activity recorded.", stMuted)
				return
			}
			for i := 0; i < shown; i++ {
				drawAppRow(c, x, y+1+i, w, d.Day.Apps[i], i, d.Day.Total, g)
			}
			if n > shown {
				c.Text(x+1, y+1+shown, fmt.Sprintf("+%d more", n-shown), stMuted)
			}
		},
	}
}

func drawAppRow(c *Canvas, x, y, w int, a App, index int, total int64, g Glyphs) {
	nameW := w * 30 / 100
	if nameW < 10 {
		nameW = 10
	}
	if nameW > 24 {
		nameW = 24
	}
	const durW = 7
	const pctW = 4
	barW := w - nameW - durW - pctW - 4
	if barW < 6 || w < 56 {
		barW = 0
	}

	cx := x
	cx = c.Text(cx, y, PadRight(appName(a.ID), nameW), stText)
	if barW > 0 {
		cx = c.Text(cx, y, " ", stDefault)
		full := 0
		if total > 0 {
			full = int(float64(barW)*float64(a.Seconds)/float64(total) + 0.5)
		}
		if full < 1 && a.Seconds > 0 {
			full = 1
		}
		if full > barW {
			full = barW
		}
		c.Text(cx, y, strings.Repeat(string(g.Bar), full), Style{FG: appColor(index)})
		cx += full
		c.Text(cx, y, strings.Repeat(string(g.BarEmpty), barW-full), stBorder)
		cx += barW - full
		cx = c.Text(cx, y, " ", stDefault)
	}
	cx = c.Text(cx, y, PadLeft(fmtDur(a.Seconds), durW), stText)
	c.Text(cx, y, " "+PadLeft(pct(a.Seconds, total), pctW), stMuted)
}

func windowsSection(d Data, width int, g Glyphs, max int) section {
	if max <= 0 {
		return section{h: 0}
	}
	n := len(d.Day.Windows)
	shown := n
	if shown > max {
		shown = max
	}
	h := 1 + shown
	if shown == 0 {
		h = 2
	}
	if n > shown {
		h++
	}
	return section{
		h: h,
		draw: func(c *Canvas, x, y, w int) {
			drawSectionHeader(c, x, y, w, "TOP WINDOWS", "", g)
			if shown == 0 {
				c.Text(x+1, y+1, "No window titles.", stMuted)
				return
			}
			for i := 0; i < shown; i++ {
				drawWindowRow(c, x, y+1+i, w, d.Day.Windows[i])
			}
			if n > shown {
				c.Text(x+1, y+1+shown, fmt.Sprintf("+%d more", n-shown), stMuted)
			}
		},
	}
}

func drawWindowRow(c *Canvas, x, y, w int, item Window) {
	const durW = 7
	appW := 0
	if w >= 58 {
		appW = 10
	}
	labelW := w - durW - 1
	if appW > 0 {
		labelW = w - durW - appW - 3
	}
	if labelW < 4 {
		labelW = w - durW - 1
		appW = 0
	}
	cx := x
	cx = c.Text(cx, y, PadRight(item.Label, labelW), stText)
	if appW > 0 {
		cx = c.Text(cx, y, " · ", stMuted)
		cx = c.Text(cx, y, PadRight(appName(item.AppID), appW), stMuted)
	}
	c.Text(cx, y, PadLeft(fmtDur(item.Seconds), durW), stText)
}

func mediaSection(d Data, width int, g Glyphs, detail int) section {
	max := 3
	if detail >= 3 {
		max = 5
	}
	n := len(d.Day.Media)
	shown := n
	if shown > max {
		shown = max
	}
	h := 2
	if shown > 0 {
		h = 2 + shown
	}
	if n > shown {
		h++
	}
	return section{
		h: h,
		draw: func(c *Canvas, x, y, w int) {
			drawSectionHeader(c, x, y, w, "MEDIA", "", g)
			if shown == 0 {
				c.Text(x+1, y+1, "No playback.", stMuted)
				return
			}
			cx := c.Text(x+1, y+1, fmtDur(d.Day.MediaTotal), stAccent)
			c.Text(cx, y+1, " played", stMuted)
			for i := 0; i < shown; i++ {
				m := d.Day.Media[i]
				c.Text(x+1, y+2+i, PadRight(Truncate(m.Label, w-10), w-9), stText)
				c.Text(x+w-7, y+2+i, PadLeft(fmtDur(m.Seconds), 6), stMuted)
			}
			if n > shown {
				c.Text(x+1, y+2+shown, fmt.Sprintf("+%d more", n-shown), stMuted)
			}
		},
	}
}

func overallSection(d Data, width int, g Glyphs, detail int) section {
	type row struct {
		label string
		value string
		style Style
	}
	var rows []row
	if d.Overall.Days == 0 {
		rows = []row{{"", "No history yet.", stMuted}}
	} else {
		rows = append(rows,
			row{"DAYS", fmt.Sprintf("%d days", d.Overall.Days), stText},
			row{"TOTAL", fmtDur(d.Overall.Total), stAccent},
			row{"AVG", fmtDur(d.Overall.Avg) + "/day", stText},
		)
		if detail >= 2 {
			rows = append(rows,
				row{"HIGHEST", fmtDur(d.Overall.HighestSeconds) + " · " + d.Overall.HighestDate, stText},
				row{"TOP APP", appName(d.Overall.TopApp) + " " + fmtDur(d.Overall.TopAppSeconds), stText},
				row{"7D AVG", fmtDur(d.Overall.SevenDayAvg), stText},
			)
		}
		if detail >= 3 && d.Overall.FirstDate != "" {
			rows = append(rows, row{"SINCE", d.Overall.FirstDate, stMuted})
		}
	}
	h := 1 + len(rows)
	return section{
		h: h,
		draw: func(c *Canvas, x, y, w int) {
			drawSectionHeader(c, x, y, w, "OVERALL", "", g)
			labelW := 8
			if w < 16 {
				labelW = 5
			}
			for i, r := range rows {
				yy := y + 1 + i
				if r.label == "" {
					c.Text(x+1, yy, Truncate(r.value, w-1), r.style)
					continue
				}
				cx := c.Text(x+1, yy, PadRight(r.label, labelW), stMuted)
				c.Text(cx, yy, Truncate(r.value, w-1-StringWidth(PadRight(r.label, labelW))), r.style)
			}
		},
	}
}

func timelineSection(d Data, width int, g Glyphs, detail int, fullscreen bool) section {
	entries := d.Day.Timeline
	title := "TIMELINE"
	right := ""
	more := 0
	if detail == 2 {
		title = "RECENT ACTIVITY"
		if len(entries) > 6 {
			entries = entries[len(entries)-6:]
			right = fmt.Sprintf("last 6 of %d", len(d.Day.Timeline))
		}
	} else if !fullscreen && len(entries) > 200 {
		more = len(entries) - 200
		entries = entries[len(entries)-200:]
		right = fmt.Sprintf("last 200 of %d", len(d.Day.Timeline))
	}
	n := len(entries)
	h := 1 + n
	if n == 0 {
		h = 2
	}
	if more > 0 {
		h++
	}
	return section{
		h: h,
		draw: func(c *Canvas, x, y, w int) {
			drawSectionHeader(c, x, y, w, title, right, g)
			if n == 0 {
				c.Text(x+1, y+1, "No activity recorded.", stMuted)
				return
			}
			for i, e := range entries {
				drawTimelineRow(c, x, y+1+i, w, e)
			}
			if more > 0 {
				c.Text(x+1, y+1+n, fmt.Sprintf("… %d earlier entries", more), stMuted)
			}
		},
	}
}

func drawTimelineRow(c *Canvas, x, y, w int, e Entry) {
	const timeW = 5
	const durW = 6
	appW := 10
	if w < 60 {
		appW = 8
	}
	titleW := w - timeW - appW - durW - 3
	if titleW < 4 {
		titleW = 0
	}
	cx := x
	cx = c.Text(cx, y, time.Unix(e.Start, 0).In(time.Local).Format("15:04"), stMuted)
	cx = c.Text(cx, y, " ", stDefault)
	cx = c.Text(cx, y, PadRight(appName(e.AppID), appW), stAccent)
	if titleW > 0 {
		cx = c.Text(cx, y, " ", stDefault)
		cx = c.Text(cx, y, PadRight(e.Title, titleW), stText)
	}
	c.Text(cx, y, PadLeft(fmtDur(e.Seconds), durW), stText)
}

func drawHeader(c *Canvas, d Data, width, height int, g Glyphs, fullscreen bool) {
	y := 0
	c.Text(0, y, "utrack", stAccent)
	x := 7
	date := dateLabel(d)
	if x+StringWidth(date)+1 < width {
		c.Text(x, y, date, stText)
	}

	if fullscreen {
		status := string(g.DotOn) + " daemon running"
		statusStyle := stGreen
		if !d.DaemonRunning {
			status = string(g.DotOff) + " daemon stopped"
			statusStyle = stRed
		}
		updated := "as of " + d.Now.Format("15:04:05")
		showTime := width >= 76
		rightW := StringWidth(status)
		if showTime {
			rightW += 2 + StringWidth(updated)
		}
		rx := width - rightW
		if rx > x+StringWidth(date)+1 {
			c.Text(rx, y, status, statusStyle)
			if showTime {
				c.Text(rx+StringWidth(status)+2, y, updated, stMuted)
			}
		}
	}
	if height >= 2 {
		c.HLine(0, 1, width, g.H, stBorder)
	}
}

func drawFooter(c *Canvas, d Data, width, height, footerH int, g Glyphs, opts Options, maxScroll int) {
	y := height - footerH
	if footerH >= 2 {
		c.HLine(0, y, width, g.H, stBorder)
		y++
	}
	if opts.Fullscreen {
		if d.Err != "" {
			c.Text(0, y, Truncate("! refresh failed: "+d.Err, width), stRed)
			return
		}
		keys := "q quit  ? help  h/l day  +/- detail  r refresh"
		if maxScroll > 0 {
			keys += "  j/k scroll"
		}
		if width < 72 {
			keys = "q quit  ? help  h/l day  +/- detail"
			if maxScroll > 0 {
				keys = "q quit  ? help  h/l day  j/k scroll"
			}
		}
		c.Text(0, y, Truncate(keys, width), stMuted)
		right := fmt.Sprintf("detail %d · auto %ds", d.Detail, RefreshSeconds)
		rw := StringWidth(right)
		if width > StringWidth(keys)+rw+2 {
			c.Text(width-rw, y, right, stMuted)
		}
	} else {
		text := fmt.Sprintf("utrack status · detail %d", d.Detail)
		c.Text(0, y, Truncate(text, width), stMuted)
	}
}

func drawHelp(c *Canvas, d Data, width, bodyTop, bodyH int, g Glyphs) {
	lines := []line{
		{{"q / Esc / Ctrl+C", stAccent}, {"   quit", stText}},
		{{"?", stAccent}, {"                  close help", stText}},
		{{"h / l, ← / →", stAccent}, {"       previous / next day", stText}},
		{{"t", stAccent}, {"                  today", stText}},
		{{"+ / -", stAccent}, {"              detail level", stText}},
		{{"r", stAccent}, {"                  refresh", stText}},
		{{"j / k, PgUp / PgDn", stAccent}, {" scroll", stText}},
		{{"g / G", stAccent}, {"              top / bottom", stText}},
	}
	if d.Detail >= 3 {
		lines = append(lines, line{{"", stDefault}})
		lines = append(lines, line{{"DB  ", stMuted}, {d.DBPath, stMuted}})
	}
	lines = append(lines,
		line{{"", stDefault}},
		line{{"sessions", stAccent}, {" = continuous app runs", stText}},
		line{{"switches", stAccent}, {" = app changes · ", stText}, {"peak hour", stAccent}, {" = busiest clock hour", stText}},
		line{{"highest", stAccent}, {" = busiest day · ", stText}, {"hours", stAccent}, {" = 00h-23h strip", stText}},
	)
	bw := 62
	if bw > width-4 {
		bw = width - 4
	}
	if bw < 24 {
		return
	}
	bh := len(lines) + 2
	if bh > bodyH-2 {
		bh = bodyH - 2
	}
	if bh < 4 {
		return
	}
	x := (width - bw) / 2
	y := bodyTop + (bodyH-bh)/2
	c.FillRect(x, y, bw, bh, ' ', stDefault)
	c.Box(x, y, bw, bh, "HELP", stBorder, stAccent, g)
	for i := 0; i < len(lines) && i < bh-2; i++ {
		drawLine(c, x+2, y+1+i, bw-4, lines[i])
	}
}

func clock(sec int64) string {
	return time.Unix(sec, 0).In(time.Local).Format("15:04")
}

// clockRange labels a clipped range; a range ending at the next local midnight
// is shown as 24:00 rather than 00:00 so full-day coverage reads correctly.
func clockRange(first, last int64, day time.Time) string {
	end := clock(last)
	if end == "00:00" && !sameDay(time.Unix(last, 0).In(time.Local), day) {
		end = "24:00"
	}
	return clock(first) + "-" + end
}

func appName(id string) string {
	id = Sanitize(id)
	if id == "" {
		return "unknown"
	}
	if i := strings.LastIndexByte(id, '.'); i >= 0 && i < len(id)-1 {
		return id[i+1:]
	}
	return id
}

func appColor(i int) uint8 {
	if len(appPalette) == 0 {
		return 0
	}
	return appPalette[i%len(appPalette)]
}

func pct(part, total int64) string {
	if total <= 0 {
		return "0%"
	}
	p := (part*100 + total/2) / total
	if p < 0 {
		p = 0
	}
	if p > 100 {
		p = 100
	}
	return fmt.Sprintf("%d%%", p)
}

func fmtDur(s int64) string {
	if s <= 0 {
		return "0m"
	}
	if s < 60 {
		return fmt.Sprintf("%ds", s)
	}
	m := s / 60
	if m < 60 {
		return fmt.Sprintf("%dm", m)
	}
	h := m / 60
	m %= 60
	if m == 0 {
		return fmt.Sprintf("%dh", h)
	}
	return fmt.Sprintf("%dh%02dm", h, m)
}

func dateLabel(d Data) string {
	date := d.Day.Date
	yesterday := d.Now.AddDate(0, 0, -1)
	switch {
	case sameDay(date, d.Now):
		return "Today · " + date.Format("Mon 02 Jan 2006")
	case sameDay(date, yesterday):
		return "Yesterday · " + date.Format("Mon 02 Jan 2006")
	case date.After(d.Now):
		return "Future · " + date.Format("Mon 02 Jan 2006")
	default:
		return date.Format("Mon 02 Jan 2006")
	}
}

func sameDay(a, b time.Time) bool {
	ay, am, ad := a.Date()
	by, bm, bd := b.Date()
	return ay == by && am == bm && ad == bd
}
