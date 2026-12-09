package dock

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"herdr-memo/internal/herdr"
	"herdr-memo/internal/herdr/herdrtest"
)

func TestTheRatioSentStaysWithinTheRangeHerdrAccepts(t *testing.T) {
	cases := []struct {
		split, rect int
		want        float64
	}{
		{47, 44, 0.1}, // a 44-column memo in a 47-column split would need 0.064
		{100, 5, 0.9}, // a 5-column memo would need 0.95
	}
	for _, c := range cases {
		if got := RatioFor(c.split, c.rect); got != c.want {
			t.Errorf("split %d, memo %d: ratio %v, want %v", c.split, c.rect, got, c.want)
		}
	}
}

// fakeHerdrBin is a herdr executable that records its arguments.
func fakeHerdrBin(t *testing.T) (bin, log string) {
	t.Helper()
	dir := t.TempDir()
	bin, log = filepath.Join(dir, "herdr"), filepath.Join(dir, "args")
	script := "#!/bin/sh\necho \"$@\" >> " + log + "\n"
	if err := os.WriteFile(bin, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	return bin, log
}

func TestWhenHerdrCannotSetTheRatioThePaneIsResizedThroughTheCLI(t *testing.T) {
	for _, code := range []string{"unknown_method", "invalid_request", "split_not_found"} {
		t.Run(code, func(t *testing.T) {
			srv := herdrtest.Start(t)
			srv.SetLayout(herdr.Rect{Width: 120, Height: 40},
				herdr.Split{ID: "split_1_root", Direction: "right", Rect: herdr.Rect{Width: 120, Height: 40}})
			srv.AddPane(herdrtest.Pane{ID: "w1:p1", Tab: "w1:t1", Rect: herdr.Rect{Width: 60, Height: 40}})
			srv.AddPane(herdrtest.Pane{ID: "w1:p2", Tab: "w1:t1", Rect: herdr.Rect{X: 60, Width: 60, Height: 40}})
			srv.Fail("layout.set_split_ratio", code)
			bin, log := fakeHerdrBin(t)
			if _, err := SizePane(srv.Client(), bin, "w1:p2", 38); err != nil {
				t.Fatal(err)
			}
			args, _ := os.ReadFile(log)
			// 60 columns down to 38 is 22 of the split's 120; toward the right narrows the rightmost pane.
			if got := strings.TrimSpace(string(args)); got != "pane resize --pane w1:p2 --direction right --amount 0.1833" {
				t.Fatalf("herdr %s", got)
			}
		})
	}
}

// Herdr may have set the ratio already; a relative CLI resize on top would move the pane twice.
func TestWhenHerdrDoesNotAnswerTheRatioThePaneIsNotResizedAgain(t *testing.T) {
	srv := herdrtest.Start(t)
	srv.SetLayout(herdr.Rect{Width: 120, Height: 40},
		herdr.Split{ID: "split_1_root", Direction: "right", Rect: herdr.Rect{Width: 120, Height: 40}})
	srv.AddPane(herdrtest.Pane{ID: "w1:p1", Tab: "w1:t1", Rect: herdr.Rect{Width: 60, Height: 40}})
	srv.AddPane(herdrtest.Pane{ID: "w1:p2", Tab: "w1:t1", Rect: herdr.Rect{X: 60, Width: 60, Height: 40}})
	srv.Silence("layout.set_split_ratio")
	bin, log := fakeHerdrBin(t)
	if _, err := SizePane(srv.Client(), bin, "w1:p2", 38); err == nil {
		t.Fatal("the unanswered request was not reported")
	}
	if args, _ := os.ReadFile(log); len(args) != 0 {
		t.Fatalf("herdr %s", args)
	}
}
