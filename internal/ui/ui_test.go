package ui

import "testing"

func TestTheCursorRowAlwaysStaysOnScreen(t *testing.T) {
	cases := []struct{ top, cursor, height, want int }{
		{0, 5, 10, 0},  // already visible
		{0, 9, 10, 0},  // on the last row
		{0, 10, 10, 1}, // one below the last row
		{8, 3, 10, 3},  // above the first row
		{0, 0, 1, 0},
	}
	for _, c := range cases {
		if got := scrollTop(c.top, c.cursor, c.height); got != c.want {
			t.Errorf("top %d cursor %d height %d: got %d, want %d", c.top, c.cursor, c.height, got, c.want)
		}
	}
}
