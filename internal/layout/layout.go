package layout

import "frameflow/internal/config"

// Rect represents a screen rectangle in pixels.
type Rect struct {
	X int
	Y int
	W int
	H int
}

// Compute calculates snap target rectangles for `count` windows (capped at `maxWindows` in [2,4]).
func Compute(workArea Rect, count int, maxWindows int, style string, outer config.Padding, gap int) []Rect {
	if count <= 0 {
		return nil
	}
	if maxWindows < 2 {
		maxWindows = 2
	} else if maxWindows > 4 {
		maxWindows = 4
	}
	if count > maxWindows {
		count = maxWindows
	}
	if gap < 0 {
		gap = 0
	}

	usable := Rect{
		X: workArea.X + outer.Left,
		Y: workArea.Y + outer.Top,
		W: workArea.W - outer.Left - outer.Right,
		H: workArea.H - outer.Top - outer.Bottom,
	}
	if usable.W < 100 || usable.H < 100 {
		usable = workArea
	}

	if count == 1 {
		return []Rect{usable}
	}

	switch style {
	case "columns":
		return splitColumns(usable, count, gap)
	case "rows":
		return splitRows(usable, count, gap)
	case "master-stack":
		return masterStack(usable, count, gap)
	default: // "auto"
		switch count {
		case 2:
			return splitColumns(usable, 2, gap)
		case 3:
			return masterStack(usable, 3, gap)
		case 4:
			return grid2x2(usable, gap)
		}
	}
	return []Rect{usable}
}

func splitColumns(area Rect, n int, gap int) []Rect {
	totalGap := gap * (n - 1)
	availW := area.W - totalGap
	colW := availW / n
	rem := availW % n

	out := make([]Rect, n)
	curX := area.X
	for i := 0; i < n; i++ {
		w := colW
		if i < rem {
			w++
		}
		out[i] = Rect{X: curX, Y: area.Y, W: w, H: area.H}
		curX += w + gap
	}
	return out
}

func splitRows(area Rect, n int, gap int) []Rect {
	totalGap := gap * (n - 1)
	availH := area.H - totalGap
	rowH := availH / n
	rem := availH % n

	out := make([]Rect, n)
	curY := area.Y
	for i := 0; i < n; i++ {
		h := rowH
		if i < rem {
			h++
		}
		out[i] = Rect{X: area.X, Y: curY, W: area.W, H: h}
		curY += h + gap
	}
	return out
}

func masterStack(area Rect, n int, gap int) []Rect {
	cols := splitColumns(area, 2, gap)
	master := cols[0]
	stackArea := cols[1]
	stackRects := splitRows(stackArea, n-1, gap)
	out := make([]Rect, 0, n)
	out = append(out, master)
	out = append(out, stackRects...)
	return out
}

func grid2x2(area Rect, gap int) []Rect {
	rows := splitRows(area, 2, gap)
	top := splitColumns(rows[0], 2, gap)
	bottom := splitColumns(rows[1], 2, gap)
	return []Rect{top[0], top[1], bottom[0], bottom[1]}
}
