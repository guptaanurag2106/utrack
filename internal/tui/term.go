package tui

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"
	"unsafe"
)

// Key is a decoded terminal key.
type Key int

const (
	KeyRune Key = iota
	KeyEsc
	KeyCtrlC
	KeyUp
	KeyDown
	KeyLeft
	KeyRight
	KeyPgUp
	KeyPgDown
	KeyHome
	KeyEnd
	KeyWheelUp
	KeyWheelDown
	KeyMouse
	KeyUnknown
)

// Event is one terminal input event.
type Event struct {
	Key  Key
	Rune rune
}

// Terminal owns raw mode and the alternate screen. Leave is idempotent.
type Terminal struct {
	in  *os.File
	out *os.File
	old syscall.Termios
	raw bool
	alt bool
}

func NewTerminal(in, out *os.File) *Terminal {
	return &Terminal{in: in, out: out}
}

func IsTerminal(f *os.File) bool {
	if f == nil {
		return false
	}
	var t syscall.Termios
	return ioctl(f.Fd(), syscall.TCGETS, unsafe.Pointer(&t)) == nil
}

func (t *Terminal) Enter() error {
	if t.in == nil || t.out == nil || !IsTerminal(t.in) {
		return fmt.Errorf("stdin is not a terminal")
	}
	old, err := getTermios(t.in.Fd())
	if err != nil {
		return err
	}
	raw := old
	raw.Iflag &^= syscall.IGNBRK | syscall.BRKINT | syscall.PARMRK | syscall.ISTRIP |
		syscall.INLCR | syscall.IGNCR | syscall.ICRNL | syscall.IXON
	raw.Oflag &^= syscall.OPOST
	raw.Lflag &^= syscall.ECHO | syscall.ECHONL | syscall.ICANON | syscall.ISIG | syscall.IEXTEN
	raw.Cflag &^= syscall.CSIZE | syscall.PARENB
	raw.Cflag |= syscall.CS8
	raw.Cc[syscall.VMIN] = 1
	raw.Cc[syscall.VTIME] = 0
	if err := setTermios(t.in.Fd(), &raw); err != nil {
		return err
	}
	t.old = old
	t.raw = true
	if _, err := t.out.WriteString("\x1b[?1049h\x1b[?25l\x1b[?1000h\x1b[?1006h\x1b[2J\x1b[H"); err != nil {
		t.Leave()
		return err
	}
	t.alt = true
	return nil
}

func (t *Terminal) Leave() {
	if t.out != nil {
		_, _ = t.out.WriteString("\x1b[?1000l\x1b[?1006l\x1b[0m\x1b[?25h\x1b[?1049l")
	}
	if t.raw {
		_ = setTermios(t.in.Fd(), &t.old)
		t.raw = false
	}
	t.alt = false
}

func (t *Terminal) Write(s string) error {
	_, err := t.out.WriteString(s)
	return err
}

// TerminalSize reports the size of f when it is a terminal.
func TerminalSize(f *os.File) (int, int, bool) {
	if f == nil {
		return 0, 0, false
	}
	return terminalSize(f.Fd())
}

func (t *Terminal) Size() (int, int) {
	w, h := 80, 24
	ok := false
	if t.out != nil {
		if ww, hh, found := terminalSize(t.out.Fd()); found {
			w, h = ww, hh
			ok = true
		}
	}
	if !ok {
		if v := os.Getenv("COLUMNS"); v != "" {
			if n, err := strconv.Atoi(v); err == nil && n > 0 {
				w = n
			}
		}
		if v := os.Getenv("LINES"); v != "" {
			if n, err := strconv.Atoi(v); err == nil && n > 0 {
				h = n
			}
		}
	}
	if w < 20 {
		w = 20
	}
	if h < 6 {
		h = 6
	}
	return w, h
}

func getTermios(fd uintptr) (syscall.Termios, error) {
	var t syscall.Termios
	if err := ioctl(fd, syscall.TCGETS, unsafe.Pointer(&t)); err != nil {
		return t, err
	}
	return t, nil
}

func setTermios(fd uintptr, t *syscall.Termios) error {
	return ioctl(fd, syscall.TCSETS, unsafe.Pointer(t))
}

func ioctl(fd uintptr, req uintptr, arg unsafe.Pointer) error {
	_, _, errno := syscall.Syscall6(syscall.SYS_IOCTL, fd, req, uintptr(arg), 0, 0, 0)
	if errno != 0 {
		return errno
	}
	return nil
}

type winsize struct {
	Row, Col, Xpixel, Ypixel uint16
}

func terminalSize(fd uintptr) (int, int, bool) {
	var ws winsize
	if err := ioctl(fd, syscall.TIOCGWINSZ, unsafe.Pointer(&ws)); err != nil {
		return 0, 0, false
	}
	if ws.Col == 0 || ws.Row == 0 {
		return 0, 0, false
	}
	return int(ws.Col), int(ws.Row), true
}

// Events decodes input in a background goroutine. The goroutine exits when
// stdin closes or the process exits.
func (t *Terminal) Events() <-chan Event {
	ch := make(chan Event, 32)
	go func() {
		defer close(ch)
		br := bufio.NewReader(t.in)
		fd := int(t.in.Fd())
		for {
			b, err := br.ReadByte()
			if err != nil {
				return
			}
			switch b {
			case 3:
				ch <- Event{Key: KeyCtrlC}
			case 4:
				ch <- Event{Key: KeyCtrlC}
			case 27:
				ch <- readEscape(br, fd)
			default:
				if b < utf8.RuneSelf {
					ch <- Event{Key: KeyRune, Rune: rune(b)}
					continue
				}
				_ = br.UnreadByte()
				r, _, err := br.ReadRune()
				if err != nil {
					return
				}
				ch <- Event{Key: KeyRune, Rune: r}
			}
		}
	}()
	return ch
}

func readEscape(br *bufio.Reader, fd int) Event {
	if !readableWithin(br, fd, 30*time.Millisecond) {
		return Event{Key: KeyEsc}
	}
	b, err := br.ReadByte()
	if err != nil {
		return Event{Key: KeyEsc}
	}
	if b != '[' && b != 'O' {
		return Event{Key: KeyUnknown}
	}
	var seq []byte
	for len(seq) < 12 && readableWithin(br, fd, 30*time.Millisecond) {
		c, err := br.ReadByte()
		if err != nil {
			break
		}
		seq = append(seq, c)
		if c >= 0x40 && c <= 0x7e {
			break
		}
	}
	s := string(seq)
	switch s {
	case "H", "1~", "7~":
		return Event{Key: KeyHome}
	case "F", "4~", "8~":
		return Event{Key: KeyEnd}
	case "5~":
		return Event{Key: KeyPgUp}
	case "6~":
		return Event{Key: KeyPgDown}
	}
	// Arrow/Home/End sequences may carry modifier parameters (e.g. "1;5C").
	if len(s) > 0 {
		switch s[len(s)-1] {
		case 'A':
			return Event{Key: KeyUp}
		case 'B':
			return Event{Key: KeyDown}
		case 'C':
			return Event{Key: KeyRight}
		case 'D':
			return Event{Key: KeyLeft}
		case 'H':
			return Event{Key: KeyHome}
		case 'F':
			return Event{Key: KeyEnd}
		}
	}
	if strings.HasPrefix(s, "<") && (strings.HasSuffix(s, "M") || strings.HasSuffix(s, "m")) {
		body := s[1 : len(s)-1]
		parts := strings.Split(body, ";")
		if len(parts) >= 1 {
			if btn, err := strconv.Atoi(parts[0]); err == nil {
				switch btn &^ (4 | 8 | 16) {
				case 64:
					return Event{Key: KeyWheelUp}
				case 65:
					return Event{Key: KeyWheelDown}
				}
			}
		}
		return Event{Key: KeyMouse}
	}
	return Event{Key: KeyUnknown}
}

func readableWithin(br *bufio.Reader, fd int, d time.Duration) bool {
	if br.Buffered() > 0 {
		return true
	}
	if fd < 0 || fd >= 1024 {
		return false
	}
	var rfds syscall.FdSet
	rfds.Bits[fd/64] |= 1 << (uint(fd) % 64)
	tv := syscall.NsecToTimeval(d.Nanoseconds())
	n, err := syscall.Select(fd+1, &rfds, nil, nil, &tv)
	return err == nil && n > 0
}
