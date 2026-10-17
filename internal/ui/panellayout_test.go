package ui

import (
	"fmt"
	"testing"
)

// The chrome every layout case assumes: the 6-column workspace rail
// and the default 30-column sidebar (+2 border when shown).
const (
	testRailW    = 6
	testSidebarW = 30
)

func TestPanelLayoutCompute(t *testing.T) {
	type want struct{ msgW, msgB, thrW, thrB int }
	tests := []struct {
		name        string
		width       int
		sidebar     bool
		thread      bool
		threadFront bool
		want        want
	}{
		{"no thread", 120, true, false, false, want{80, 2, 0, 0}},
		{"80 stacked, thread front", 80, true, true, true, want{0, 0, 40, 2}},
		{"80 stacked, channel front", 80, true, true, false, want{40, 2, 0, 0}},
		{"120 stacked, thread front", 120, true, true, true, want{0, 0, 80, 2}},
		{"120 stacked, channel front", 120, true, true, false, want{80, 2, 0, 0}},
		{"140 stacked, thread front", 140, true, true, true, want{0, 0, 100, 2}},
		{"161 one below threshold, thread front", 161, true, true, true, want{0, 0, 121, 2}},
		{"161 one below threshold, channel front", 161, true, true, false, want{121, 2, 0, 0}},
		{"162 threshold, both minima", 162, true, true, true, want{40, 2, 80, 2}},
		{"162 threshold, front irrelevant", 162, true, true, false, want{40, 2, 80, 2}},
		{"200 thread lifted to 80", 200, true, true, false, want{78, 2, 80, 2}},
		{"300 35% already above 80", 300, true, true, false, want{167, 2, 91, 2}},
		{"sidebar hidden 129 stacked", 129, false, true, true, want{0, 0, 121, 2}},
		{"sidebar hidden 130 side by side", 130, false, true, true, want{40, 2, 80, 2}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := newPanelLayout()
			f := l.Compute(tt.width, 30, testRailW, testSidebarW, tt.sidebar, tt.thread, tt.threadFront)
			got := want{f.MsgWidth, f.MsgBorder, f.ThreadWidth, f.ThreadBorder}
			if got != tt.want {
				t.Fatalf("widths = %+v, want %+v", got, tt.want)
			}
			sbEnd := testRailW
			if tt.sidebar {
				sbEnd += testSidebarW + 2
			}
			if l.sidebarEnd != sbEnd || l.msgEnd != sbEnd+got.msgW+got.msgB || l.threadEnd != tt.width {
				t.Errorf("bands = rail %d / sidebar %d / msg %d / thread %d, want sidebarEnd %d, msgEnd %d, threadEnd %d",
					l.railWidth, l.sidebarEnd, l.msgEnd, l.threadEnd, sbEnd, sbEnd+got.msgW+got.msgB, tt.width)
			}
			if f.ContentHeight != 29 {
				t.Errorf("ContentHeight = %d, want 29", f.ContentHeight)
			}
		})
	}
}

func TestPanelLayoutCompute_Sweep(t *testing.T) {
	const floorPaneW = 10
	for width := 20; width <= 300; width++ {
		for _, sidebar := range []bool{true, false} {
			for _, thread := range []bool{true, false} {
				for _, front := range []bool{true, false} {
					l := newPanelLayout()
					f := l.Compute(width, 30, testRailW, testSidebarW, sidebar, thread, front)
					area := width - testRailW
					if sidebar {
						area -= testSidebarW + 2
					}
					where := func() string {
						return fmt.Sprintf("width %d sidebar %v thread %v front %v", width, sidebar, thread, front)
					}
					if f.MsgWidth < 0 || f.ThreadWidth < 0 {
						t.Fatalf("%s: negative width %+v", where(), f)
					}
					msgDrawn, thrDrawn := f.MsgBorder > 0, f.ThreadBorder > 0
					if !msgDrawn && !thrDrawn {
						t.Fatalf("%s: no content pane drawn", where())
					}
					if !thread && thrDrawn {
						t.Fatalf("%s: thread drawn with no thread open", where())
					}
					sideBySide := thread && area-4 >= 120
					if thread && sideBySide != (msgDrawn && thrDrawn) {
						t.Fatalf("%s: side by side = %v, want %v", where(), msgDrawn && thrDrawn, sideBySide)
					}
					if sideBySide && (f.ThreadWidth < 80 || f.MsgWidth < 40) {
						t.Fatalf("%s: side by side below minima %+v", where(), f)
					}
					if thread && !sideBySide && thrDrawn != front {
						t.Fatalf("%s: stacked pane is thread=%v, want %v", where(), thrDrawn, front)
					}
					if area-2 >= floorPaneW && l.threadEnd != width {
						t.Fatalf("%s: bands end at %d, want %d", where(), l.threadEnd, width)
					}
				}
			}
		}
	}
}

// TestPanelLayoutCompute_RailHidden covers railWidth 0 (the rail hidden
// by hide_workspace_rail or ctrl+g): the six columns go to the content
// panes, the sidebar band starts at column 0, and no x falls in the
// rail band.
func TestPanelLayoutCompute_RailHidden(t *testing.T) {
	for _, sidebar := range []bool{true, false} {
		t.Run(fmt.Sprintf("sidebar %v", sidebar), func(t *testing.T) {
			shown := newPanelLayout()
			fs := shown.Compute(120, 30, testRailW, testSidebarW, sidebar, false, false)
			hidden := newPanelLayout()
			fh := hidden.Compute(120, 30, 0, testSidebarW, sidebar, false, false)

			if fh.RailWidth != 0 || hidden.RailWidth() != 0 {
				t.Fatalf("RailWidth = %d / band %d, want 0", fh.RailWidth, hidden.RailWidth())
			}
			if fh.SidebarWidth != fs.SidebarWidth {
				t.Errorf("SidebarWidth = %d, want %d (unchanged)", fh.SidebarWidth, fs.SidebarWidth)
			}
			if fh.MsgWidth != fs.MsgWidth+testRailW {
				t.Errorf("MsgWidth = %d, want %d (the rail's columns handed over)", fh.MsgWidth, fs.MsgWidth+testRailW)
			}
			if hidden.sidebarEnd != shown.sidebarEnd-testRailW || hidden.threadEnd != 120 {
				t.Errorf("bands sidebar %d / thread %d, want %d / 120",
					hidden.sidebarEnd, hidden.threadEnd, shown.sidebarEnd-testRailW)
			}

			// Column 0 is the sidebar when shown, else the messages pane.
			want := PanelMessages
			if sidebar {
				want = PanelSidebar
			}
			if p, _, _, _ := hidden.PanelAt(0, 5, 30, sidebar, false); p != want {
				t.Errorf("PanelAt(0, 5) = %v, want %v", p, want)
			}
			if p, _, _, _ := shown.PanelAt(0, 5, 30, sidebar, false); p != PanelWorkspace {
				t.Errorf("rail shown: PanelAt(0, 5) = %v, want PanelWorkspace", p)
			}
		})
	}
}
