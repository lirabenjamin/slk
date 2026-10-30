package ui

import (
	"testing"

	"github.com/gammons/slk/internal/cache"
)

func closedTestSummaries() []cache.ThreadSummary {
	return []cache.ThreadSummary{
		{ChannelID: "C1", ThreadTS: "1.0", ParentText: "p1", ChannelName: "g1"},
		{ChannelID: "C2", ThreadTS: "2.0", ParentText: "p2", ChannelName: "g2", Closed: true},
	}
}

// TestThreadsView_HTogglesClosed: H in the Threads view hides closed
// threads and a second H shows them again.
func TestThreadsView_HTogglesClosed(t *testing.T) {
	a := newTestAppWithThreadsView(t, closedTestSummaries())
	a.Update(keyPress('H'))
	if !a.threadsView.HideClosed() || len(a.threadsView.Summaries()) != 1 {
		t.Fatalf("after H: hide=%v n=%d, want true/1", a.threadsView.HideClosed(), len(a.threadsView.Summaries()))
	}
	a.Update(keyPress('H'))
	if a.threadsView.HideClosed() || len(a.threadsView.Summaries()) != 2 {
		t.Fatalf("after second H: hide=%v n=%d, want false/2", a.threadsView.HideClosed(), len(a.threadsView.Summaries()))
	}
}

// TestThreadsView_HOutsideThreadsViewIsInert: H does nothing to the
// filter outside the Threads view.
func TestThreadsView_HOutsideThreadsViewIsInert(t *testing.T) {
	a := newTestApp(t, append(normalOpts(), withThreadsView(closedTestSummaries()))...)
	a.Update(keyPress('H'))
	if a.threadsView.HideClosed() {
		t.Error("H toggled the Threads filter from the channel view")
	}
}

// TestThreadsView_OwnHeartClosesLive: the current user's heart on a
// thread parent (WS echo or own reaction) closes the thread in the
// Threads view; removing it reopens it; other users' hearts and other
// emoji do nothing.
func TestThreadsView_OwnHeartClosesLive(t *testing.T) {
	a := newTestAppWithThreadsView(t, closedTestSummaries())
	a.SetCurrentUserID("ME")
	closed := func() bool {
		for _, s := range a.threadsView.Summaries() {
			if s.ThreadTS == "1.0" {
				return s.Closed
			}
		}
		t.Fatal("thread 1.0 missing")
		return false
	}
	a.Update(ReactionAddedMsg{ChannelID: "C1", MessageTS: "1.0", UserID: "OTHER", Emoji: "heart"})
	a.Update(ReactionAddedMsg{ChannelID: "C1", MessageTS: "1.0", UserID: "ME", Emoji: "tada"})
	if closed() {
		t.Fatal("another user's heart or a non-heart emoji closed the thread")
	}
	a.Update(ReactionAddedMsg{ChannelID: "C1", MessageTS: "1.0", UserID: "ME", Emoji: "heart"})
	if !closed() {
		t.Fatal("own heart did not close the thread")
	}
	a.Update(ReactionRemovedMsg{ChannelID: "C1", MessageTS: "1.0", UserID: "ME", Emoji: "heart"})
	if closed() {
		t.Fatal("removing own heart did not reopen the thread")
	}
	// Own reaction sent from bslk: the optimistic path goes through the
	// same updateReactionOnMessage helper.
	a.updateReactionOnMessage("C1", "1.0", "heart", "ME", false)
	if !closed() {
		t.Fatal("optimistic own heart did not close the thread")
	}
}
