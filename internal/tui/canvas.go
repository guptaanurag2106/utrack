package tui

import (
	"strconv"
	"strings"
)

// Style is a small terminal style. FG is a 256-colour index; zero means the
// terminal default.
type Style struct {
	FG      uint8
	Bold    bool
	Dim     bool
	Reverse bool
}

type cell struct {
	r    rune
	s    Style
	cont bool
}

// Canvas is a cell buffer. Drawing through it keeps ANSI escapes out of width
// calculations and makes truncation/clipping deterministic.
type Canvas struct {
	W, H  int
	cells []cell

	clipX, clipY, clipW, clipH int
	clipped                    bool
}

func NewCanvas(w, h int) *Canvas {
	if w < 0 {
		w = 0
	}
	if h < 0 {
		h = 0
	}
	c := &Canvas{W: w, H: h, cells: make([]cell, w*h)}
	for i := range c.cells {
		c.cells[i].r = ' '
	}
	return c
}

func (c *Canvas) SetClip(x, y, w, h int) {
	if x < 0 {
		w += x
		x = 0
	}
	if y < 0 {
		h += y
		y = 0
	}
	if x+w > c.W {
		w = c.W - x
	}
	if y+h > c.H {
		h = c.H - y
	}
	if w < 0 {
		w = 0
	}
	if h < 0 {
		h = 0
	}
	c.clipX, c.clipY, c.clipW, c.clipH = x, y, w, h
	c.clipped = true
}

func (c *Canvas) ClearClip() { c.clipped = false }

func (c *Canvas) inClip(x, y int) bool {
	if x < 0 || y < 0 || x >= c.W || y >= c.H {
		return false
	}
	if !c.clipped {
		return true
	}
	return x >= c.clipX && y >= c.clipY && x < c.clipX+c.clipW && y < c.clipY+c.clipH
}

func (c *Canvas) at(x, y int) *cell {
	if x < 0 || y < 0 || x >= c.W || y >= c.H {
		return nil
	}
	return &c.cells[y*c.W+x]
}

// Set writes one narrow cell, repairing any wide rune it partially overwrites.
func (c *Canvas) Set(x, y int, r rune, s Style) {
	if !c.inClip(x, y) {
		return
	}
	if cl := c.at(x, y); cl != nil && cl.cont && x > 0 {
		if left := c.at(x-1, y); left != nil {
			*left = cell{r: ' ', s: left.s}
		}
	}
	if cl := c.at(x+1, y); cl != nil && cl.cont {
		*cl = cell{r: ' ', s: cl.s}
	}
	*c.at(x, y) = cell{r: r, s: s}
}

// SetWide writes a two-cell rune. If it does not fit, a space is written.
func (c *Canvas) SetWide(x, y int, r rune, s Style) {
	if !c.inClip(x, y) {
		return
	}
	if !c.inClip(x+1, y) {
		c.Set(x, y, ' ', s)
		return
	}
	c.Set(x, y, r, s)
	*c.at(x+1, y) = cell{s: s, cont: true}
}

// Text draws s and returns the next x position. Control characters are dropped.
func (c *Canvas) Text(x, y int, s string, st Style) int {
	for _, r := range s {
		if r == 0 {
			continue
		}
		if r == '\n' || r == '\r' || r == '\t' {
			r = ' '
		}
		if r < 32 || (r >= 0x7f && r < 0xa0) {
			continue
		}
		w := RuneWidth(r)
		if w == 0 {
			continue
		}
		if w == 2 {
			if x+2 > c.W {
				break
			}
			c.SetWide(x, y, r, st)
			x += 2
			continue
		}
		if x >= c.W {
			break
		}
		c.Set(x, y, r, st)
		x++
	}
	return x
}

func (c *Canvas) FillRect(x, y, w, h int, r rune, s Style) {
	for yy := y; yy < y+h; yy++ {
		for xx := x; xx < x+w; xx++ {
			c.Set(xx, yy, r, s)
		}
	}
}

func (c *Canvas) HLine(x, y, w int, r rune, s Style) {
	for i := 0; i < w; i++ {
		c.Set(x+i, y, r, s)
	}
}

func (c *Canvas) VLine(x, y, h int, r rune, s Style) {
	for i := 0; i < h; i++ {
		c.Set(x, y+i, r, s)
	}
}

// Box draws a border and an optional title in the top edge.
func (c *Canvas) Box(x, y, w, h int, title string, border, titleStyle Style, g Glyphs) {
	if w < 2 || h < 2 {
		return
	}
	c.Set(x, y, g.TL, border)
	c.Set(x+w-1, y, g.TR, border)
	c.Set(x, y+h-1, g.BL, border)
	c.Set(x+w-1, y+h-1, g.BR, border)
	c.HLine(x+1, y, w-2, g.H, border)
	c.HLine(x+1, y+h-1, w-2, g.H, border)
	c.VLine(x, y+1, h-2, g.V, border)
	c.VLine(x+w-1, y+1, h-2, g.V, border)
	if title != "" {
		t := " " + Truncate(title, w-4) + " "
		c.Text(x+2, y, t, titleStyle)
	}
}

func sgr(s Style) string {
	var b strings.Builder
	b.WriteString("\x1b[0m")
	if s.Bold {
		b.WriteString("\x1b[1m")
	}
	if s.Dim {
		b.WriteString("\x1b[2m")
	}
	if s.Reverse {
		b.WriteString("\x1b[7m")
	}
	if s.FG != 0 {
		b.WriteString("\x1b[38;5;")
		b.WriteString(strconv.Itoa(int(s.FG)))
		b.WriteByte('m')
	}
	return b.String()
}

// Render serialises the canvas. With colour disabled no SGR sequences are
// emitted at all, which also makes plain output safe to pipe.
func (c *Canvas) Render(color, crlf bool) string {
	eol := "\n"
	if crlf {
		eol = "\r\n"
	}
	var b strings.Builder
	b.Grow(c.W * c.H)
	for y := 0; y < c.H; y++ {
		var cur Style
		styled := false
		for x := 0; x < c.W; x++ {
			cl := c.cells[y*c.W+x]
			if cl.cont {
				continue
			}
			if color && cl.s != cur {
				b.WriteString(sgr(cl.s))
				cur = cl.s
				styled = true
			}
			if cl.r == 0 {
				b.WriteByte(' ')
			} else {
				b.WriteRune(cl.r)
			}
		}
		if color && styled {
			b.WriteString("\x1b[0m")
		}
		if y < c.H-1 {
			b.WriteString(eol)
		}
	}
	return b.String()
}

// Glyphs centralizes Unicode/ASCII substitutions.
type Glyphs struct {
	TL, TR, BL, BR rune
	H, V           rune
	Bar, BarEmpty  rune
	DotOn, DotOff  rune
	Spark          []rune
}

var UnicodeGlyphs = Glyphs{
	TL: '┌', TR: '┐', BL: '└', BR: '┘', H: '─', V: '│',
	Bar: '█', BarEmpty: '░', DotOn: '●', DotOff: '○',
	Spark: []rune{'▁', '▂', '▃', '▄', '▅', '▆', '▇', '█'},
}

var ASCIIGlyphs = Glyphs{
	TL: '+', TR: '+', BL: '+', BR: '+', H: '-', V: '|',
	Bar: '#', BarEmpty: '-', DotOn: '*', DotOff: 'o',
	Spark: []rune{'.', ':', '-', '=', '+', '*', '#', '@'},
}
