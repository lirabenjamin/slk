package core

import "testing"

func TestThreadClosed(t *testing.T) {
	cases := []struct {
		name string
		rs   []ReactionItem
		want bool
	}{
		{"none", nil, false},
		{"self heart", []ReactionItem{{Emoji: "heart", Count: 1, HasReacted: true}}, true},
		{"other heart", []ReactionItem{{Emoji: "heart", Count: 1}}, false},
		{"self other emoji", []ReactionItem{{Emoji: "heavy_heart_exclamation", HasReacted: true}}, false},
		{"mixed", []ReactionItem{{Emoji: "+1", HasReacted: true}, {Emoji: "heart", HasReacted: true}}, true},
	}
	for _, c := range cases {
		if got := ThreadClosed(c.rs); got != c.want {
			t.Errorf("%s: ThreadClosed = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestIsClosingReaction(t *testing.T) {
	if !IsClosingReaction("heart", "U1", "U1") {
		t.Error("self heart should close")
	}
	if IsClosingReaction("heart", "U2", "U1") {
		t.Error("another user's heart should not close")
	}
	if IsClosingReaction("thumbsup", "U1", "U1") {
		t.Error("non-heart should not close")
	}
	if IsClosingReaction("heart", "", "") {
		t.Error("unknown self must not close")
	}
}
