package dock

import (
	"fmt"
	"math"
	"os/exec"
	"strconv"

	"herdr-memo/internal/herdr"
)

// SizePane makes the pane's split leave rectWidth columns, borders included, for the pane.
// It returns the layout after the change.
func SizePane(c herdr.Client, herdrBin, paneID string, rectWidth int) (herdr.Layout, error) {
	lay, err := c.Layout(paneID)
	if err != nil {
		return lay, err
	}
	split, path, ok := SplitBeside(lay, paneID)
	if !ok || split.Rect.Width <= 0 {
		return lay, fmt.Errorf("pane %s has no left neighbor to share width with", paneID)
	}
	err = c.SetSplitRatio(paneID, path, RatioFor(split.Rect.Width, rectWidth))
	if herdr.IsCode(err, "invalid_request") {
		err = resizeWithCLI(herdrBin, paneID, lay, split, rectWidth)
	}
	if err != nil {
		return lay, err
	}
	return c.Layout(paneID)
}

// resizeWithCLI is for a Herdr without layout.set_split_ratio. pane resize moves the ratio by an
// amount instead of setting it, and a resize toward the right on the rightmost pane narrows it.
func resizeWithCLI(herdrBin, paneID string, lay herdr.Layout, split herdr.Split, rectWidth int) error {
	current := 0
	for _, p := range lay.Panes {
		if p.PaneID == paneID {
			current = p.Rect.Width
		}
	}
	amount := float64(current-rectWidth) / float64(split.Rect.Width)
	direction := "right"
	if amount < 0 {
		direction = "left"
	}
	out, err := exec.Command(herdrBin, "pane", "resize", "--pane", paneID, "--direction", direction,
		"--amount", strconv.FormatFloat(math.Abs(amount), 'f', 4, 64)).CombinedOutput()
	if err != nil {
		return fmt.Errorf("pane resize: %v: %s", err, out)
	}
	return nil
}
