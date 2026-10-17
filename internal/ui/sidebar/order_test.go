package sidebar

import (
	"reflect"
	"testing"
)

// visibleIDs returns the filtered (display-order) channel IDs in section.
func visibleIDs(m *Model, section string) []string {
	var out []string
	for _, idx := range m.filtered {
		if m.sectionFor(m.items[idx]) == section {
			out = append(out, m.items[idx].ID)
		}
	}
	return out
}

func orderFixture() Model {
	return New([]ChannelItem{
		{ID: "Cz", Name: "zeta", Type: "channel"},
		{ID: "Ca", Name: "#Alpha", Type: "channel"},
		{ID: "Cm", Name: "mid", Type: "private"},
		{ID: "Cb", Name: "beta", Type: "channel"},
		{ID: "D2", Name: "Zoe", Type: "dm"},
		{ID: "D1", Name: "adam", Type: "dm"},
	})
}

func TestSortModeDefaultKeepsInputOrder(t *testing.T) {
	m := orderFixture()
	if got, want := visibleIDs(&m, defaultChannelsSection), []string{"Cz", "Ca", "Cm", "Cb"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("default order = %v, want %v", got, want)
	}
}

func TestSortModeAlpha(t *testing.T) {
	m := orderFixture()
	m.SetSortMode(SortAlpha)
	if got, want := visibleIDs(&m, defaultChannelsSection), []string{"Ca", "Cb", "Cm", "Cz"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("alpha channels = %v, want %v (case-insensitive, leading # ignored)", got, want)
	}
	if got, want := visibleIDs(&m, defaultDMSection), []string{"D1", "D2"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("alpha DMs = %v, want %v", got, want)
	}
	m.SetSortMode("bogus")
	if got, want := visibleIDs(&m, defaultChannelsSection), []string{"Cz", "Ca", "Cm", "Cb"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("unknown mode should fall back to slack order, got %v", got)
	}
}

func TestSortAlphaRespectsColonNAnnotations(t *testing.T) {
	m := New([]ChannelItem{
		{ID: "C1", Name: "aaa", Type: "channel", Section: "S"},
		{ID: "C2", Name: "zzz", Type: "channel", Section: "S", ChannelOrder: 1},
		{ID: "C3", Name: "bbb", Type: "channel", Section: "S"},
	})
	m.SetSortMode(SortAlpha)
	if got, want := visibleIDs(&m, "S"), []string{"C2", "C1", "C3"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestMoveSelectedUpDownAndBoundaries(t *testing.T) {
	m := orderFixture()
	m.SetSortMode(SortAlpha)
	m.ToggleCollapse(defaultChannelsSection) // expand so channels are navigable

	m.SelectByID("Cb")
	if !m.MoveSelected(-1) {
		t.Fatal("move up from second row should succeed")
	}
	if got, want := visibleIDs(&m, defaultChannelsSection), []string{"Cb", "Ca", "Cm", "Cz"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("after up = %v, want %v", got, want)
	}
	if m.SelectedID() != "Cb" {
		t.Fatalf("cursor should follow moved channel, on %s", m.SelectedID())
	}
	if m.MoveSelected(-1) {
		t.Fatal("move up at top should be a no-op")
	}

	m.SelectByID("Cz")
	if m.MoveSelected(1) {
		t.Fatal("move down at bottom should be a no-op")
	}
	if !m.MoveSelected(-1) {
		t.Fatal("move up from bottom should succeed")
	}
	if got, want := visibleIDs(&m, defaultChannelsSection), []string{"Cb", "Ca", "Cz", "Cm"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("after second move = %v, want %v", got, want)
	}
	// Moving only touches its own section.
	if got, want := visibleIDs(&m, defaultDMSection), []string{"D1", "D2"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("DMs changed: %v", got)
	}
	if got := m.CustomOrder(); !reflect.DeepEqual(got, map[string][]string{defaultChannelsSection: {"Cb", "Ca", "Cz", "Cm"}}) {
		t.Fatalf("custom order = %v", got)
	}
}

func TestMoveSelectedNoChannel(t *testing.T) {
	m := orderFixture()
	m.SelectThreadsRow()
	if m.MoveSelected(1) {
		t.Fatal("move with Threads row selected should be a no-op")
	}
}

func TestCustomOrderRoundTripAndNewChannelRule(t *testing.T) {
	m := orderFixture()
	m.SetSortMode(SortAlpha)
	m.ToggleCollapse(defaultChannelsSection)
	m.SelectByID("Cz")
	m.MoveSelected(-1)
	saved := m.CustomOrder()

	// Restart: a fresh model with the saved order plus a channel that
	// was not in the snapshot.
	base := orderFixture()
	m2 := New(append(base.AllItems(),
		ChannelItem{ID: "Cn", Name: "new", Type: "channel"},
		ChannelItem{ID: "Cc", Name: "charlie", Type: "channel"},
	))
	m2.SetSortMode(SortAlpha)
	m2.SetCustomOrder(saved)
	// Saved channels keep their custom order; unsaved ones follow,
	// alphabetically.
	want := []string{"Ca", "Cb", "Cz", "Cm", "Cc", "Cn"}
	if got := visibleIDs(&m2, defaultChannelsSection); !reflect.DeepEqual(got, want) {
		t.Fatalf("restored order = %v, want %v", got, want)
	}

	// A move after restart folds the newcomers into the saved list.
	m2.ToggleCollapse(defaultChannelsSection)
	m2.SelectByID("Cn")
	m2.MoveSelected(-1)
	if got, want := m2.CustomOrder()[defaultChannelsSection], []string{"Ca", "Cb", "Cz", "Cm", "Cn", "Cc"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("order after move = %v, want %v", got, want)
	}

	m2.SetCustomOrder(nil)
	if got, want := visibleIDs(&m2, defaultChannelsSection), []string{"Ca", "Cb", "Cc", "Cm", "Cn", "Cz"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("after reset = %v, want %v", got, want)
	}
}

func TestMoveSelectedSkipsHiddenNeighbours(t *testing.T) {
	m := New([]ChannelItem{
		{ID: "C1", Name: "one", Type: "channel", Section: "S"},
		{ID: "C2", Name: "two", Type: "channel", Section: "S"},
		{ID: "C3", Name: "three", Type: "channel", Section: "S"},
	})
	m.SetFilter("t") // hides "one"; "two" and "three" stay visible
	m.SelectByID("C3")
	if !m.MoveSelected(-1) {
		t.Fatal("move up should swap with visible neighbour C2")
	}
	if got, want := m.CustomOrder()["S"], []string{"C1", "C3", "C2"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("order = %v, want %v (hidden C1 keeps its slot)", got, want)
	}
	if m.MoveSelected(-1) {
		t.Fatal("C3 is now the top visible row; move up should be a no-op")
	}
}
