package dock

import (
	"strconv"
	"strings"

	"herdr-memo/internal/herdr"
)

const (
	DefaultCols = 36
	// Chrome is the columns a split pane spends on its left and right border around a full-screen program.
	Chrome = 2
	// minNeighbor is the narrowest pane, borders included, the memo may leave beside it.
	// A narrower neighbor cannot show a coding agent, so the memo opens as a popup instead.
	minNeighbor = 40
)

// Cols is the memo's inner width: the remembered one, or DefaultCols when none is remembered.
func Cols(remembered int) int {
	if remembered <= 0 {
		return DefaultCols
	}
	return remembered
}

func Fits(targetWidth, cols int) bool {
	return targetWidth-(cols+Chrome) >= minNeighbor
}

// The pane on the tab's right edge that shares rows with the focused pane, so the memo appears at
// the right of what the user is looking at.
func Target(l herdr.Layout, focused string) (paneID string, width int, ok bool) {
	right := l.Area.X + l.Area.Width
	focusRect, _ := l.PaneRect(focused)
	best, bestOverlaps := -1, false
	for i, p := range l.Panes {
		if p.Rect.X+p.Rect.Width != right {
			continue
		}
		overlaps := rowsOverlap(p.Rect, focusRect)
		if best < 0 || overlaps && !bestOverlaps || overlaps == bestOverlaps && p.Rect.Height > l.Panes[best].Rect.Height {
			best, bestOverlaps = i, overlaps
		}
	}
	if best < 0 {
		return "", 0, false
	}
	return l.Panes[best].PaneID, l.Panes[best].Rect.Width, true
}

func rowsOverlap(a, b herdr.Rect) bool { return a.Y < b.Y+b.Height && b.Y < a.Y+a.Height }

// SplitBeside finds the split that sets the pane's width against its left neighbor: the innermost
// left-right split whose right edge is the pane's right edge. path addresses it for layout.set_split_ratio.
func SplitBeside(l herdr.Layout, paneID string) (split herdr.Split, path []bool, ok bool) {
	rect, found := l.PaneRect(paneID)
	if !found {
		return herdr.Split{}, nil, false
	}
	for _, s := range l.Splits {
		r := s.Rect
		if s.Direction != "right" || r.X >= rect.X || r.X+r.Width != rect.X+rect.Width || !rowsOverlap(r, rect) {
			continue
		}
		if !ok || r.Width < split.Rect.Width {
			split, ok = s, true
		}
	}
	if !ok {
		return herdr.Split{}, nil, false
	}
	path, ok = splitPath(split.ID)
	return split, path, ok
}

// splitPath turns a split id such as "split_3_root" or "split_3_101" into its path from the root.
func splitPath(id string) ([]bool, bool) {
	i := strings.LastIndexByte(id, '_')
	if i < 0 {
		return nil, false
	}
	tail := id[i+1:]
	if tail == "root" {
		return []bool{}, true
	}
	if _, err := strconv.ParseUint(tail, 2, 64); err != nil {
		return nil, false
	}
	path := make([]bool, len(tail))
	for j, c := range tail {
		path[j] = c == '1'
	}
	return path, true
}

// RatioFor is the share of the left side that leaves rectWidth columns on the right, within the
// 0.1 to 0.9 Herdr keeps every split in.
func RatioFor(splitWidth, rectWidth int) float64 {
	return min(max(float64(splitWidth-rectWidth)/float64(splitWidth), 0.1), 0.9)
}
