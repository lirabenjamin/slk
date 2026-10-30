package messages

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

// TestReplyIndicator_ClosedThread: a parent carrying the current user's
// heart gets a ✓ on its replies indicator; an open one does not.
func TestReplyIndicator_ClosedThread(t *testing.T) {
	msgs := []MessageItem{
		{TS: "1.0", UserName: "alice", Text: "open parent", Timestamp: "10:30 AM", ReplyCount: 2},
		{TS: "2.0", UserName: "bob", Text: "closed parent", Timestamp: "10:31 AM", ReplyCount: 1,
			Reactions: []ReactionItem{{Emoji: "heart", Count: 1, HasReacted: true}}},
	}
	m := New(msgs, "general")
	view := ansi.Strip(m.View(30, 60))
	if !strings.Contains(view, "[2 replies ->]") || strings.Contains(view, "[2 replies ->] ✓") {
		t.Errorf("open indicator wrong:\n%s", view)
	}
	if !strings.Contains(view, "[1 reply ->] ✓") {
		t.Errorf("closed indicator lacks ✓:\n%s", view)
	}
}
