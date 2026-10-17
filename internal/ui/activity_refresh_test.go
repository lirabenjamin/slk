package ui

import (
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/gammons/slk/internal/core"
	"github.com/gammons/slk/internal/ids"
	"github.com/gammons/slk/internal/ui/messages"
)

// fetchCall records one ActivityService.Fetch call.
type fetchCall struct {
	team       ids.TeamID
	unreadOnly bool
}

// activityRefreshApp is an App in T1 (user U-ME) whose Activity fetches
// are recorded and answered with items. Both refresh delays are a
// millisecond so ticks can be run on their real timers.
func activityRefreshApp(t *testing.T, items ...core.ActivityItem) (*App, chan fetchCall) {
	t.Helper()
	a := newTestApp(t, withSize(120, 30), withActiveTeam("T1"))
	a.currentUserID = "U-ME"
	a.activityRefreshDelay = time.Millisecond
	a.activityPollInterval = time.Millisecond
	calls := make(chan fetchCall, 16)
	a.SetActivityService(core.NewActivityService(core.ActivityServiceFuncs{
		Fetch: func(team ids.TeamID, limit int, unreadOnly bool) core.Msg {
			calls <- fetchCall{team, unreadOnly}
			return ActivityListLoadedMsg{TeamID: string(team), Items: items}
		},
	}))
	return a, calls
}

// fetchesWithin collects the fetches recorded on calls within wait.
func fetchesWithin(calls chan fetchCall, wait time.Duration) []fetchCall {
	var out []fetchCall
	timeout := time.After(wait)
	for {
		select {
		case c := <-calls:
			out = append(out, c)
		case <-timeout:
			return out
		}
	}
}

// countDelivered runs cmd the way the runtime does (batch members
// concurrently) and counts the messages of type T it delivers within
// wait. Unlike deliveredMsgs it can show that none is delivered.
func countDelivered[T any](cmd tea.Cmd, wait time.Duration) int {
	ch := make(chan T, 16)
	var run func(tea.Cmd)
	run = func(c tea.Cmd) {
		if c == nil {
			return
		}
		msg := c()
		if batch, ok := msg.(tea.BatchMsg); ok {
			for _, sub := range batch {
				go run(sub)
			}
			return
		}
		if m, ok := msg.(T); ok {
			ch <- m
		}
	}
	go run(cmd)
	n := 0
	timeout := time.After(wait)
	for {
		select {
		case <-ch:
			n++
		case <-timeout:
			return n
		}
	}
}

func threadReply(user, ts string) NewMessageMsg {
	return NewMessageMsg{TeamID: "T1", ChannelID: "C1", Message: messages.MessageItem{
		TS: ts, ThreadTS: "1.0", UserID: user, Text: "done",
	}}
}

func TestActivityRefresh_ThreadReplySchedulesFetch(t *testing.T) {
	a, calls := activityRefreshApp(t)
	_, cmd := a.Update(threadReply("B-BOT", "2.0"))
	tick := deliveredMsgs[activityRefreshMsg](t, cmd)[0]

	_, cmd = a.Update(tick)
	deliveredMsgs[ActivityListLoadedMsg](t, cmd)
	if got := fetchesWithin(calls, 50*time.Millisecond); len(got) != 1 || got[0] != (fetchCall{"T1", false}) {
		t.Fatalf("fetches = %+v, want one for T1 with unreadOnly=false", got)
	}
}

func TestActivityRefresh_DMAndMentionAreCandidates(t *testing.T) {
	a, _ := activityRefreshApp(t)
	a.setChannelLookupFuncForTest(func(id ids.ChannelID) (string, string, bool) {
		if id == "D1" {
			return "drew", "dm", true
		}
		return "general", "channel", true
	})
	cases := []struct {
		name string
		msg  NewMessageMsg
		want bool
	}{
		{"dm", NewMessageMsg{ChannelID: "D1", Message: messages.MessageItem{TS: "2.0", UserID: "U2", Text: "hi"}}, true},
		{"mention", NewMessageMsg{ChannelID: "C1", Message: messages.MessageItem{TS: "2.0", UserID: "U2", Text: "<@U-ME> look"}}, true},
		{"here", NewMessageMsg{ChannelID: "C1", Message: messages.MessageItem{TS: "2.0", UserID: "U2", Text: "<!here> lunch"}}, true},
		{"plain channel message", NewMessageMsg{ChannelID: "C1", Message: messages.MessageItem{TS: "2.0", UserID: "U2", Text: "hi"}}, false},
		{"thread parent", NewMessageMsg{ChannelID: "C1", Message: messages.MessageItem{TS: "2.0", ThreadTS: "2.0", UserID: "U2"}}, false},
		{"edit", NewMessageMsg{ChannelID: "D1", Message: messages.MessageItem{TS: "2.0", UserID: "U2", IsEdited: true}}, false},
	}
	for _, c := range cases {
		if got := a.isActivityCandidate(c.msg); got != c.want {
			t.Errorf("%s: candidate = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestActivityRefresh_BurstCoalesces(t *testing.T) {
	a, calls := activityRefreshApp(t)
	a.activityRefreshDelay = 50 * time.Millisecond
	_, first := a.Update(threadReply("U2", "2.0"))
	_, second := a.Update(threadReply("U3", "3.0"))
	_, third := a.Update(threadReply("U4", "4.0"))

	if n := countDelivered[activityRefreshMsg](tea.Batch(second, third), 200*time.Millisecond); n != 0 {
		t.Fatalf("later events in the burst armed %d more refreshes, want 0", n)
	}
	tick := deliveredMsgs[activityRefreshMsg](t, first)[0]
	_, cmd := a.Update(tick)
	deliveredMsgs[ActivityListLoadedMsg](t, cmd)
	if got := fetchesWithin(calls, 50*time.Millisecond); len(got) != 1 {
		t.Fatalf("burst caused %d fetches, want 1", len(got))
	}
	// The window closed, so the next candidate opens a new one.
	_, cmd = a.Update(threadReply("U5", "5.0"))
	deliveredMsgs[activityRefreshMsg](t, cmd)
}

func TestActivityRefresh_OwnMessageDoesNotTrigger(t *testing.T) {
	a, _ := activityRefreshApp(t)
	_, cmd := a.Update(threadReply("U-ME", "2.0"))
	if n := countDelivered[activityRefreshMsg](cmd, 100*time.Millisecond); n != 0 || a.activityRefreshPending {
		t.Fatalf("own reply armed a refresh (%d delivered, pending %v)", n, a.activityRefreshPending)
	}
}

func TestActivityRefresh_OtherWorkspaceDoesNotTrigger(t *testing.T) {
	a, _ := activityRefreshApp(t)
	m := threadReply("U2", "2.0")
	m.TeamID = "T2"
	_, cmd := a.Update(m)
	if n := countDelivered[activityRefreshMsg](cmd, 100*time.Millisecond); n != 0 || a.activityRefreshPending {
		t.Fatalf("T2 reply armed a refresh in T1 (%d delivered, pending %v)", n, a.activityRefreshPending)
	}
}

func TestActivityPoll_TickFetchesAndRearmsOnce(t *testing.T) {
	a, calls := activityRefreshApp(t)
	a.activityView.ToggleUnreadOnly()
	tick := deliveredMsgs[activityPollMsg](t, a.startActivityPoll())[0]

	_, cmd := a.Update(tick)
	if n := countDelivered[activityPollMsg](cmd, 200*time.Millisecond); n != 1 {
		t.Fatalf("poll tick re-armed %d ticks, want exactly 1", n)
	}
	if got := fetchesWithin(calls, 50*time.Millisecond); len(got) != 1 || got[0] != (fetchCall{"T1", true}) {
		t.Fatalf("fetches = %+v, want one for T1 with unreadOnly=true", got)
	}
}

func TestActivityPoll_StaleGenerationDropped(t *testing.T) {
	a, calls := activityRefreshApp(t)
	old := deliveredMsgs[activityPollMsg](t, a.startActivityPoll())[0]
	a.startActivityPoll() // e.g. a workspace switch restarts the loop

	_, cmd := a.Update(old)
	if cmd != nil {
		t.Fatalf("stale poll tick returned a command; its chain must end")
	}
	if got := fetchesWithin(calls, 0); len(got) != 0 {
		t.Fatalf("stale poll tick fetched: %+v", got)
	}
}

func TestActivityRefresh_PreservesSelection(t *testing.T) {
	a, _ := activityRefreshApp(t)
	a.Update(ActivityViewActivatedMsg{})
	a.Update(ActivityListLoadedMsg{TeamID: "T1", Items: []core.ActivityItem{
		unreadMention("k1"), unreadMention("k2"), unreadMention("k3"),
	}})
	a.activityView.MoveDown()
	a.activityView.MoveDown()
	if got := selectedActivity(t, a).Key; got != "k3" {
		t.Fatalf("setup: selected %s, want k3", got)
	}
	// A new item lands on top; the cursor stays on k3.
	a.Update(ActivityListLoadedMsg{TeamID: "T1", Items: []core.ActivityItem{
		unreadMention("k0"), unreadMention("k1"), unreadMention("k2"), unreadMention("k3"),
	}})
	if got := selectedActivity(t, a).Key; got != "k3" {
		t.Fatalf("refresh moved the selection to %s, want k3", got)
	}
}

func TestActivityRefresh_KeepsInFlightReadState(t *testing.T) {
	a, _ := activityReadApp(t, nil, unreadMention("k1"), unreadMention("k2"))
	// U marks k1 read; the request is in flight and not answered yet.
	a.Update(keyPress('U'))
	if selectedActivity(t, a).IsUnread {
		t.Fatal("setup: U did not mark k1 read")
	}
	// A refresh lands before Slack has applied it and still says unread.
	a.Update(ActivityListLoadedMsg{TeamID: "T1", Items: []core.ActivityItem{
		unreadMention("k1"), unreadMention("k2"),
	}})
	if selectedActivity(t, a).IsUnread {
		t.Error("refresh clobbered k1's in-flight read state")
	}
	if got := a.sidebar.ActivityUnreadCount(); got != 1 {
		t.Errorf("badge = %d after refresh, want 1", got)
	}
}
