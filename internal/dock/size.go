package dock

import (
	"context"
	"fmt"
	"math"
	"os/exec"
	"strconv"
	"time"

	"herdr-memo/internal/herdr"
)

// SizePane makes the pane's split leave rectWidth columns, borders included, for the pane.
// It returns the layout after the change.
func SizePane(c herdr.Client, herdrBin, paneID string, rectWidth int) (herdr.Layout, error) {
	lay, err := c.Layout(paneID)
	if err != nil {
		return lay, err
	}
	rect, found := lay.PaneRect(paneID)
	split, path, ok := SplitBeside(lay, paneID)
	if !found || !ok || split.Rect.Width <= 0 {
		return lay, fmt.Errorf("pane %s has no left neighbor to share width with", paneID)
	}
	// Any error answer falls back to the CLI: Herdr has retired API methods before, answering
	// unknown_method or invalid_request. A missing answer does not: Herdr may have set the ratio, and
	// the CLI's relative resize would then move the pane a second time.
	err = c.SetSplitRatio(paneID, path, RatioFor(split.Rect.Width, rectWidth))
	if herdr.Refused(err) {
		err = resizeWithCLI(herdrBin, paneID, rect.Width, split.Rect.Width, rectWidth)
	}
	if err != nil {
		return lay, err
	}
	return c.Layout(paneID)
}

// resizeWithCLI is for a Herdr without layout.set_split_ratio. pane resize moves the ratio by an
// amount instead of setting it, and a resize toward the right on the rightmost pane narrows it.
func resizeWithCLI(herdrBin, paneID string, current, splitWidth, rectWidth int) error {
	amount := float64(current-rectWidth) / float64(splitWidth)
	direction := "right"
	if amount < 0 {
		direction = "left"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, herdrBin, "pane", "resize", "--pane", paneID, "--direction", direction,
		"--amount", strconv.FormatFloat(math.Abs(amount), 'f', 4, 64)).CombinedOutput()
	if err != nil {
		return fmt.Errorf("pane resize: %v: %s", err, out)
	}
	return nil
}
