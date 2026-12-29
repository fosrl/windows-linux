package ui

import (
	"testing"

	"github.com/wailsapp/wails/v3/pkg/application"
)

func TestLayerAnchor(t *testing.T) {
	// A 2560x1440 screen to the right of a 1920 wide one.
	screen := application.Rect{X: 1920, Y: 0, Width: 2560, Height: 1440}
	tests := []struct {
		name             string
		bounds           application.Rect
		right, bottom    bool
		marginX, marginY int
	}{
		{"bottom right corner", application.Rect{X: 3534, Y: 800, Width: 946, Height: 640}, true, true, 0, 0},
		{"top right, under a tray icon", application.Rect{X: 3334, Y: 0, Width: 946, Height: 640}, true, false, 200, 0},
		{"top left corner", application.Rect{X: 1920, Y: 0, Width: 946, Height: 640}, false, false, 0, 0},
		{"bottom left, off the corner", application.Rect{X: 2020, Y: 780, Width: 946, Height: 640}, false, true, 100, 20},
		{"hanging off the screen", application.Rect{X: 1900, Y: -10, Width: 946, Height: 640}, false, false, 0, 0},
	}
	for _, tt := range tests {
		right, bottom, marginX, marginY := layerAnchor(tt.bounds, screen)
		if right != tt.right || bottom != tt.bottom || marginX != tt.marginX || marginY != tt.marginY {
			t.Errorf("%s: got right=%v bottom=%v margins %d,%d; want right=%v bottom=%v margins %d,%d",
				tt.name, right, bottom, marginX, marginY, tt.right, tt.bottom, tt.marginX, tt.marginY)
		}
	}
}

func TestTrayFallbackCorner(t *testing.T) {
	work := application.Rect{X: 100, Y: 50, Width: 1000, Height: 500}
	for corner, want := range map[string]application.Point{
		"":            {X: 1099, Y: 549},
		"top-right":   {X: 1099, Y: 50},
		"bottom-left": {X: 100, Y: 549},
		"top-left":    {X: 100, Y: 50},
	} {
		t.Setenv("PANGOLIN_TRAY_CORNER", corner)
		if got := trayFallbackCorner(work); got != want {
			t.Errorf("corner %q: got %+v, want %+v", corner, got, want)
		}
	}
}
