package tui

import (
	"bufio"
	"strings"
	"testing"
)

func decodeEscape(t *testing.T, s string) Event {
	t.Helper()
	br := bufio.NewReader(strings.NewReader(s))
	b, err := br.ReadByte()
	if err != nil || b != 0x1b {
		t.Fatalf("input %q does not start with ESC", s)
	}
	return readEscape(br, -1)
}

func TestReadEscapeMouseAndKeys(t *testing.T) {
	tests := []struct {
		in   string
		want Key
	}{
		{"\x1b[<0;10;5M", KeyMouse},
		{"\x1b[<0;10;5m", KeyMouse},
		{"\x1b[<64;10;5M", KeyWheelUp},
		{"\x1b[<65;10;5M", KeyWheelDown},
		{"\x1b[<68;10;5M", KeyWheelUp}, // shift + wheel
		{"\x1b[A", KeyUp},
		{"\x1b[1;5C", KeyRight},
		{"\x1b[5~", KeyPgUp},
		{"\x1bq", KeyUnknown}, // Alt+key must not quit the TUI
	}
	for _, tc := range tests {
		if got := decodeEscape(t, tc.in); got.Key != tc.want {
			t.Errorf("%q decoded to key %d, want %d", tc.in, got.Key, tc.want)
		}
	}
}

func TestReadEscapeBareEsc(t *testing.T) {
	br := bufio.NewReader(strings.NewReader(""))
	if got := readEscape(br, -1); got.Key != KeyEsc {
		t.Fatalf("bare ESC decoded to key %d, want KeyEsc", got.Key)
	}
}
