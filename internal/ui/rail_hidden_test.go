// internal/ui/rail_hidden_test.go
package ui

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/gammons/slk/internal/ui/workspace"
)

// railHiddenOpts is the golden fixture plus two workspaces, so the rail
// has tiles ("AL", "BE") whose absence the hidden-rail view can prove.
func railHiddenOpts() []testOpt {
	return append(goldenFixtureOpts(), withWorkspaces(
		workspace.WorkspaceItem{ID: "T1", Name: "alpha", Initials: "AL"},
		workspace.WorkspaceItem{ID: "T2", Name: "beta", Initials: "BE"},
	))
}

// TestView_RailHiddenStartsAtSidebar renders the full View with the
// rail shown and hidden. Shown, columns 0-5 hold the rail tiles and the
// sidebar starts at column 6. Hidden, column 0 is the sidebar's border,
// every content row's sidebar is the shown frame's sidebar shifted six
// columns left, no rail tile is drawn anywhere, and the status row
// carries no rail spacer.
func TestView_RailHiddenStartsAtSidebar(t *testing.T) {
	shownApp := newGoldenApp(t, railHiddenOpts()...)
	shown := strings.Split(ansi.Strip(shownApp.View().Content), "\n")

	hiddenApp := newGoldenApp(t, railHiddenOpts()...)
	hiddenApp.ToggleWorkspaceRail()
	hidden := strings.Split(ansi.Strip(hiddenApp.View().Content), "\n")

	if len(hidden) != goldenBaseH || len(shown) != goldenBaseH {
		t.Fatalf("rows: shown %d, hidden %d, want %d", len(shown), len(hidden), goldenBaseH)
	}

	const railW = 6
	sidebarW := hiddenApp.sidebar.Width() + 2 // + left/right border
	contentRows := goldenBaseH - 1

	// Precondition: the shown frame really has rail tiles in the first
	// six columns, or the hidden-frame assertions below prove nothing.
	shownRail := ""
	for _, row := range shown[:contentRows] {
		shownRail += ansi.Cut(row, 0, railW)
	}
	if !strings.Contains(shownRail, "AL") || !strings.Contains(shownRail, "BE") {
		t.Fatalf("precondition: shown rail has no tiles; rail columns = %q", shownRail)
	}

	if got, want := ansi.Cut(hidden[0], 0, 1), ansi.Cut(shown[0], railW, railW+1); got != want || strings.TrimSpace(got) == "" {
		t.Errorf("hidden column 0 = %q, want the sidebar's top-left border %q", got, want)
	}
	for r := 0; r < contentRows; r++ {
		if w := ansi.StringWidth(hidden[r]); w != goldenBaseW {
			t.Errorf("hidden row %d width = %d, want %d", r, w, goldenBaseW)
		}
		if got, want := ansi.Cut(hidden[r], 0, sidebarW), ansi.Cut(shown[r], railW, railW+sidebarW); got != want {
			t.Errorf("hidden row %d sidebar = %q, want shown sidebar %q", r, got, want)
		}
		for _, tile := range []string{"AL", "BE"} {
			if strings.Contains(ansi.Cut(hidden[r], 0, railW), tile) {
				t.Errorf("hidden row %d still draws rail tile %q in columns 0-5", r, tile)
			}
		}
	}

	status := hidden[goldenBaseH-1]
	if want := ansi.Strip(hiddenApp.statusbar.View(goldenBaseW)); status != want {
		t.Errorf("hidden status row = %q, want the bare statusbar %q", status, want)
	}
}

// TestMouseClick_RailHiddenColumnZeroIsSidebar: with the rail shown,
// a click at column 0 lands on the rail (T1's tile, already active, so
// nothing happens); hidden, the same click lands on the sidebar and
// does what a click on the sidebar's first row (column 6) does with the
// rail shown.
func TestMouseClick_RailHiddenColumnZeroIsSidebar(t *testing.T) {
	click := tea.MouseClickMsg{Button: tea.MouseLeft, X: 0, Y: 1}

	shown := newTestApp(t, append(normalOpts(), withWorkspaces(
		workspace.WorkspaceItem{ID: "T1", Name: "alpha", Initials: "AL"},
	))...)
	shown.focusedPanel = PanelMessages
	_ = shown.View()
	if cmd := reduceMouseClick(shown, click); cmd != nil || shown.focusedPanel != PanelMessages {
		t.Errorf("rail shown: click at x=0 gave cmd=%v focus=%v, want nil / PanelMessages", cmd != nil, shown.focusedPanel)
	}
	want := firstMsg(drainCmd(reduceMouseClick(shown, tea.MouseClickMsg{
		Button: tea.MouseLeft, X: shown.layout.RailWidth(), Y: 1,
	})))
	if want == nil {
		t.Fatal("precondition: a click on the sidebar's first row did nothing")
	}

	hidden := newTestApp(t, append(normalOpts(), withWorkspaces(
		workspace.WorkspaceItem{ID: "T1", Name: "alpha", Initials: "AL"},
	))...)
	hidden.focusedPanel = PanelMessages
	hidden.ToggleWorkspaceRail()
	_ = hidden.View()
	msgs := drainCmd(reduceMouseClick(hidden, click))
	if hidden.focusedPanel != PanelSidebar {
		t.Errorf("rail hidden: focus = %v, want PanelSidebar", hidden.focusedPanel)
	}
	if got := firstMsg(msgs); fmt.Sprintf("%T", got) != fmt.Sprintf("%T", want) {
		t.Errorf("rail hidden: click at x=0 produced %T, want %T", got, want)
	}
}

// TestRailHidden_WorkspaceSwitchingStillWorks: the 1-9 keys and the
// workspace finder read the rail model, not the rendered rail, so both
// still switch workspaces while it is hidden.
func TestRailHidden_WorkspaceSwitchingStillWorks(t *testing.T) {
	hide := func(t *testing.T, a *App) {
		t.Helper()
		a.ToggleWorkspaceRail()
		if a.railWidth() != 0 {
			t.Fatalf("precondition: railWidth = %d, want 0", a.railWidth())
		}
	}
	wantSwitch := func(t *testing.T, cmd tea.Cmd) {
		t.Helper()
		if cmd == nil {
			t.Fatal("cmd = nil, want the workspace-switch cmd")
		}
		if msg, ok := cmd().(switchedTeamMsg); !ok || msg.teamID != "T2" {
			t.Fatalf("cmd() = %#v, want switchedTeamMsg{T2}", cmd())
		}
	}

	runKeyCases(t, ModeNormal, []keyCase{{
		name:     "2 switches to the second workspace with the rail hidden",
		opts:     workspaceOpts(),
		setup:    func(t *testing.T, a *App) { hide(t, a); wireSwitcher(t, a) },
		key:      keyPress('2'),
		wantMode: ModeNormal,
		assert:   func(t *testing.T, _ *App, cmd tea.Cmd) { wantSwitch(t, cmd) },
	}})

	runKeyCases(t, ModeWorkspaceFinder, []keyCase{{
		name:  "finder enter switches workspace with the rail hidden",
		opts:  workspaceFinderOpts(),
		setup: func(t *testing.T, a *App) { hide(t, a); openWorkspaceFinder(t, a); moveFinderDown(t, a, "beta") },
		key:   keyCode(tea.KeyEnter),

		wantMode: ModeNormal,
		assert:   func(t *testing.T, _ *App, cmd tea.Cmd) { wantSwitch(t, cmd) },
	}})
}
