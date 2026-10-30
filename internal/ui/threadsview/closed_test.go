package threadsview

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/gammons/slk/internal/cache"
)

// closedSummaries is cache order: the closed thread is newest (first).
func closedSummaries() []cache.ThreadSummary {
	return []cache.ThreadSummary{
		{
			ChannelID: "C2", ChannelName: "design", ChannelType: "channel",
			ThreadTS: "2.000000", ParentUserID: "U2", ParentText: "spec review",
			ParentTS: "2.000000", ReplyCount: 1, LastReplyTS: "4.000000", LastReplyBy: "USELF",
			Closed: true, Unread: true,
		},
		{
			ChannelID: "C1", ChannelName: "general", ChannelType: "channel",
			ThreadTS: "1.000000", ParentUserID: "U1", ParentText: "hello world",
			ParentTS: "1.000000", ReplyCount: 3, LastReplyTS: "5.000000", LastReplyBy: "U2",
		},
	}
}

func plainView(m *Model, h, w int) string {
	lines := strings.Split(ansi.Strip(m.View(h, w)), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " ")
	}
	return strings.Join(lines, "\n")
}

func TestClosed_SortsBelowOpenAndShowsMarker(t *testing.T) {
	m := New(map[string]string{"U1": "alice", "U2": "bob"}, "USELF")
	m.SetSummaries(closedSummaries())
	got := m.Summaries()
	if len(got) != 2 || got[0].ThreadTS != "1.000000" || got[1].ThreadTS != "2.000000" {
		t.Fatalf("display order = %+v, want open (1.0) then closed (2.0)", got)
	}
	out := plainView(&m, 7, 70)
	t.Logf("Threads view, one open and one closed thread:\n%s", out)
	lines := strings.Split(out, "\n")
	if strings.Contains(lines[0], "closed") {
		t.Errorf("open card header carries the closed marker: %q", lines[0])
	}
	if !strings.Contains(lines[4], "design") || !strings.Contains(lines[4], "✓ closed") {
		t.Errorf("closed card header = %q, want channel name and ✓ closed", lines[4])
	}
}

// TestClosed_RendersMuted checks the closed card's channel name is not
// styled with the primary channel-name color, while the open card's is.
func TestClosed_RendersMuted(t *testing.T) {
	open := New(nil, "USELF")
	s := closedSummaries()
	card := open.renderCard(s[1], 70, false)
	closed := open.renderCard(s[0], 70, false)
	primary := channelNameStyle().Render("general")
	if !strings.Contains(card[0], primary) {
		t.Errorf("open header lacks the primary channel-name styling: %q", card[0])
	}
	if strings.Contains(closed[0], channelNameStyle().Render("design")) {
		t.Errorf("closed header still uses the primary channel-name styling: %q", closed[0])
	}
	if !strings.Contains(closed[1], mutedStyle().Render("spec review")) {
		t.Errorf("closed preview not muted: %q", closed[1])
	}
}

func TestToggleHideClosed_FiltersAndShowsBanner(t *testing.T) {
	m := New(nil, "USELF")
	m.SetSummaries(closedSummaries())
	if m.HideClosed() {
		t.Fatal("default must show closed threads")
	}
	if !m.ToggleHideClosed() {
		t.Fatal("ToggleHideClosed should return true (now hidden)")
	}
	if got := m.Summaries(); len(got) != 1 || got[0].ThreadTS != "1.000000" {
		t.Fatalf("hidden: summaries = %+v, want only the open thread", got)
	}
	out := plainView(&m, 6, 70)
	if !strings.HasPrefix(out, "Closed threads hidden (1) · H to show") {
		t.Errorf("missing hide banner, got:\n%s", out)
	}
	if strings.Contains(out, "design") {
		t.Errorf("closed thread rendered while hidden:\n%s", out)
	}
	// Badge counts the hidden closed thread's unread too.
	if m.UnreadCount() != 1 {
		t.Errorf("UnreadCount = %d, want 1 (hidden closed thread is unread)", m.UnreadCount())
	}
	// The banner row is not clickable; row 1 is the first card.
	if m.ClickAt(0) {
		t.Error("ClickAt(0) on the banner returned true")
	}
	if !m.ClickAt(1) {
		t.Error("ClickAt(1) should hit the first card under the banner")
	}
	m.ToggleHideClosed()
	if len(m.Summaries()) != 2 {
		t.Errorf("shown again: %d summaries, want 2", len(m.Summaries()))
	}
}

func TestHideClosed_EmptyState(t *testing.T) {
	m := New(nil, "USELF")
	m.SetSummaries(closedSummaries()[:1])
	m.SetHideClosed(true)
	if out := plainView(&m, 5, 40); !strings.Contains(out, "no open threads") {
		t.Errorf("want 'no open threads', got:\n%s", out)
	}
}

func TestSetThreadClosed_LiveUpdateKeepsSelection(t *testing.T) {
	m := New(nil, "USELF")
	s := closedSummaries()
	s[0].Closed = false // both open: order is cache order (C2, C1)
	m.SetSummaries(s)
	m.MoveDown() // select C1
	v := m.Version()
	if !m.SetThreadClosed("C1", "1.000000", true) {
		t.Fatal("SetThreadClosed reported no change")
	}
	if m.Version() == v {
		t.Error("version not bumped")
	}
	if ch, _, _ := m.Selected(); ch != "C1" {
		t.Errorf("selection moved to %s, want it to follow C1", ch)
	}
	if got := m.Summaries(); got[1].ThreadTS != "1.000000" || !got[1].Closed {
		t.Errorf("closed thread should sort last, got %+v", got)
	}
	if m.SetThreadClosed("C1", "1.000000", true) {
		t.Error("repeat close reported a change")
	}
	// Reloading identical cache rows after a live patch is a no-op
	// once the cache agrees.
	m.SetHideClosed(true)
	if len(m.Summaries()) != 1 {
		t.Errorf("hidden: %d summaries, want 1", len(m.Summaries()))
	}
	m.SetThreadClosed("C1", "1.000000", false)
	if len(m.Summaries()) != 2 {
		t.Errorf("reopened: %d summaries, want 2", len(m.Summaries()))
	}
}

func TestMarkRead_UpdatesBothLists(t *testing.T) {
	m := New(nil, "USELF")
	m.SetSummaries(closedSummaries())
	m.MoveDown() // the closed, unread thread
	if !m.MarkSelectedRead() {
		t.Fatal("MarkSelectedRead reported no change")
	}
	if m.UnreadCount() != 0 {
		t.Errorf("UnreadCount = %d, want 0", m.UnreadCount())
	}
	if s, _ := m.SelectedSummary(); s.Unread {
		t.Error("displayed row still unread")
	}
}
