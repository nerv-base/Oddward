// SPDX-License-Identifier: GPL-3.0-or-later

package launcher

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/nerv-base/Oddward/internal/launcher/state"
)

func TestBrandMarkStaysInsideNavigationRail(t *testing.T) {
	s := NewShell(settled(state.Ready))
	defer s.Dispose()
	tt := ui.NewTester(s.View, 1280, 720)
	mark, ok := tt.Find("Oddward 标志")
	if !ok {
		t.Fatal("navigation is missing the named Oddward brand mark")
	}
	if mark.W != brandMarkSize || mark.H != brandMarkSize || !near(mark.X+mark.W/2, railWidth/2, 1) || mark.Y < 0 || mark.Y+mark.H > 84 {
		t.Fatalf("brand mark leaves the top-left Oddward sky pill: %+v", mark)
	}
	frame := tt.Image()
	bright := 0
	for y := int(mark.Y); y < int(mark.Y+mark.H); y++ {
		for x := int(mark.X); x < int(mark.X+mark.W); x++ {
			p := frame.RGBAAt(x, y)
			if max(p.R, p.G, p.B) > 170 {
				bright++
			}
		}
	}
	if bright < 60 {
		t.Fatalf("brand mark did not render visibly: %d bright pixels", bright)
	}
}
