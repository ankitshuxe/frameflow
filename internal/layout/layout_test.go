package layout

import (
	"testing"

	"frameflow/internal/config"
)

func TestComputeMaxWindowsClamp(t *testing.T) {
	wa := Rect{X: 0, Y: 0, W: 1920, H: 1080}
	pad := config.Padding{Top: 10, Right: 10, Bottom: 10, Left: 10}

	if got := len(Compute(wa, 5, 4, "auto", pad, 10)); got != 4 {
		t.Fatalf("expected 4 rects when count=5 max=4, got %d", got)
	}
	if got := len(Compute(wa, 5, 3, "auto", pad, 10)); got != 3 {
		t.Fatalf("expected 3 rects when count=5 max=3, got %d", got)
	}
	if got := len(Compute(wa, 5, 2, "auto", pad, 10)); got != 2 {
		t.Fatalf("expected 2 rects when count=5 max=2, got %d", got)
	}
}

func TestComputePaddingAndGap(t *testing.T) {
	wa := Rect{X: 0, Y: 0, W: 1000, H: 800}
	pad := config.Padding{Top: 20, Right: 20, Bottom: 20, Left: 20}

	// 1 window
	r1 := Compute(wa, 1, 4, "auto", pad, 10)
	if len(r1) != 1 || r1[0] != (Rect{X: 20, Y: 20, W: 960, H: 760}) {
		t.Fatalf("unexpected 1-window rect: %+v", r1)
	}

	// 2 windows with 20px gap: usable W = 960, minus 20 gap = 940 -> 470 each
	r2 := Compute(wa, 2, 4, "auto", pad, 20)
	if len(r2) != 2 {
		t.Fatalf("expected 2 rects, got %d", len(r2))
	}
	if r2[0] != (Rect{X: 20, Y: 20, W: 470, H: 760}) {
		t.Fatalf("unexpected r2[0]: %+v", r2[0])
	}
	if r2[1] != (Rect{X: 510, Y: 20, W: 470, H: 760}) {
		t.Fatalf("unexpected r2[1]: %+v", r2[1])
	}
}

func TestCompute3MasterStack(t *testing.T) {
	wa := Rect{X: 0, Y: 0, W: 1000, H: 800}
	pad := config.Padding{}
	r3 := Compute(wa, 3, 4, "auto", pad, 10)
	if len(r3) != 3 {
		t.Fatalf("expected 3 rects, got %d", len(r3))
	}
	// Master left: W=(1000-10)/2 = 495, H=800
	if r3[0] != (Rect{X: 0, Y: 0, W: 495, H: 800}) {
		t.Fatalf("unexpected master: %+v", r3[0])
	}
	// Stack right: X=505, W=495, H=(800-10)/2 = 395
	if r3[1] != (Rect{X: 505, Y: 0, W: 495, H: 395}) {
		t.Fatalf("unexpected stack[0]: %+v", r3[1])
	}
	if r3[2] != (Rect{X: 505, Y: 405, W: 495, H: 395}) {
		t.Fatalf("unexpected stack[1]: %+v", r3[2])
	}
}

func TestCompute4Grid(t *testing.T) {
	wa := Rect{X: 0, Y: 0, W: 1000, H: 800}
	pad := config.Padding{}
	r4 := Compute(wa, 4, 4, "auto", pad, 20)
	if len(r4) != 4 {
		t.Fatalf("expected 4 rects, got %d", len(r4))
	}
	// Each cell: W=(1000-20)/2=490, H=(800-20)/2=390
	expected := []Rect{
		{X: 0, Y: 0, W: 490, H: 390},
		{X: 510, Y: 0, W: 490, H: 390},
		{X: 0, Y: 410, W: 490, H: 390},
		{X: 510, Y: 410, W: 490, H: 390},
	}
	for i := range expected {
		if r4[i] != expected[i] {
			t.Fatalf("cell %d: got %+v, want %+v", i, r4[i], expected[i])
		}
	}
}
