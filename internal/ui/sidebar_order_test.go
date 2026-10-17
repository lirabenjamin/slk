package ui

import (
	"reflect"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/gammons/slk/internal/core"
	"github.com/gammons/slk/internal/ui/sidebar"
)

// fakeChannelOrder records saves and serves loads from memory.
type fakeChannelOrder struct {
	data  map[string]map[string][]string
	saves int
}

func (f *fakeChannelOrder) load(teamID string) map[string][]string { return f.data[teamID] }
func (f *fakeChannelOrder) save(teamID string, order map[string][]string) {
	f.saves++
	if f.data == nil {
		f.data = map[string]map[string][]string{}
	}
	f.data[teamID] = order
}

// sidebarRowOrder returns the given names in the order they appear in
// the rendered sidebar.
func sidebarRowOrder(t *testing.T, a *App, names ...string) []string {
	t.Helper()
	out := stripANSI(a.sidebar.View(30, 40))
	type hit struct {
		name string
		at   int
	}
	var hits []hit
	for _, n := range names {
		i := strings.Index(out, n)
		if i < 0 {
			t.Fatalf("%q not rendered in sidebar:\n%s", n, out)
		}
		hits = append(hits, hit{n, i})
	}
	for i := 1; i < len(hits); i++ {
		for j := i; j > 0 && hits[j].at < hits[j-1].at; j-- {
			hits[j], hits[j-1] = hits[j-1], hits[j]
		}
	}
	got := make([]string, len(hits))
	for i, h := range hits {
		got[i] = h.name
	}
	return got
}

func TestSidebarAlphaSortAndMoveKeyPersist(t *testing.T) {
	a := newTestApp(t, withChannels(
		sidebar.ChannelItem{ID: "C3", Name: "zulu", Type: "channel", Section: "Work"},
		sidebar.ChannelItem{ID: "C1", Name: "Alpha", Type: "channel", Section: "Work"},
		sidebar.ChannelItem{ID: "C2", Name: "mike", Type: "channel", Section: "Work"},
	))
	store := &fakeChannelOrder{}
	a.SetChannelOrderService(core.NewChannelOrderService(store.load, store.save))
	a.activeTeamID = "T1"

	if got, want := sidebarRowOrder(t, a, "zulu", "Alpha", "mike"), []string{"zulu", "Alpha", "mike"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("default render order = %v, want %v", got, want)
	}

	a.SetSidebarSort("alpha")
	if got, want := sidebarRowOrder(t, a, "zulu", "Alpha", "mike"), []string{"Alpha", "mike", "zulu"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("alpha render order = %v, want %v", got, want)
	}

	a.focusedPanel = PanelSidebar
	a.sidebar.SelectByID("C1")
	pressKey(t, a, tea.KeyPressMsg{Code: 'j', Mod: tea.ModAlt})
	if got, want := sidebarRowOrder(t, a, "zulu", "Alpha", "mike"), []string{"mike", "Alpha", "zulu"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("after alt+j = %v, want %v", got, want)
	}
	if got, want := store.data["T1"]["Work"], []string{"C2", "C1", "C3"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("saved order = %v, want %v", got, want)
	}

	pressKey(t, a, tea.KeyPressMsg{Code: tea.KeyUp, Mod: tea.ModAlt})
	if got, want := sidebarRowOrder(t, a, "zulu", "Alpha", "mike"), []string{"Alpha", "mike", "zulu"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("after alt+up = %v, want %v", got, want)
	}
	saves := store.saves
	pressKey(t, a, tea.KeyPressMsg{Code: 'k', Mod: tea.ModAlt}) // already at top
	if store.saves != saves {
		t.Fatal("no-op move at top should not save")
	}

	// Restart-equivalent: a fresh sidebar order comes from the store.
	store.data["T1"] = map[string][]string{"Work": {"C3", "C1", "C2"}}
	a.loadChannelOrder("T1")
	if got, want := sidebarRowOrder(t, a, "zulu", "Alpha", "mike"), []string{"zulu", "Alpha", "mike"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("loaded order = %v, want %v", got, want)
	}

	executeCommand(a, "resetorder")
	if got, want := sidebarRowOrder(t, a, "zulu", "Alpha", "mike"), []string{"Alpha", "mike", "zulu"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("after :resetorder = %v, want %v", got, want)
	}
	if len(store.data["T1"]) != 0 {
		t.Fatalf(":resetorder should clear saved order, have %v", store.data["T1"])
	}
}

func TestSidebarMoveKeyIgnoredOutsideSidebar(t *testing.T) {
	a := newTestApp(t, withChannels(
		sidebar.ChannelItem{ID: "C1", Name: "alpha", Type: "channel", Section: "Work"},
		sidebar.ChannelItem{ID: "C2", Name: "bravo", Type: "channel", Section: "Work"},
	))
	store := &fakeChannelOrder{}
	a.SetChannelOrderService(core.NewChannelOrderService(store.load, store.save))
	a.sidebar.SelectByID("C1")
	a.focusedPanel = PanelMessages
	pressKey(t, a, tea.KeyPressMsg{Code: 'j', Mod: tea.ModAlt})
	if store.saves != 0 || len(a.sidebar.CustomOrder()) != 0 {
		t.Fatal("alt+j with message pane focused must not reorder the sidebar")
	}
}
