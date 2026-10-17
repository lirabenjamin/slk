// internal/ui/activity_refresh.go
//
// Keeps the Activity feed (and the sidebar Activity badge) current
// while slk runs. Without it the feed was fetched only when the view
// opened and on workspace connect / switch, so a thread reply, DM or
// mention arriving over the WebSocket never showed up.
//
// Two triggers, both refetching the active workspace's activity.feed:
//
//   - Live: a NewMessageMsg that could create an activity item (a
//     thread reply, a DM / group DM message, or a mention of the user
//     or of @here/@channel/@everyone) arms one debounced refetch. Every
//     other candidate arriving before it fires joins it, so a burst
//     costs one fetch. The delay also gives Slack time to materialize
//     the item before we ask for it.
//   - Poll: every activityPollInterval, regardless of the view on
//     screen, so the badge catches anything the live trigger cannot
//     see (reactions, edits that add a mention, another client marking
//     items read). Each (re)start bumps activityPollGen, and a tick
//     from an older generation ends its chain, so a workspace switch
//     never leaves two loops running.
package ui

import (
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/gammons/slk/internal/ids"
	"github.com/gammons/slk/internal/mention"
)

// defaultActivityRefreshDelay is how long a live activity candidate
// waits before the feed is refetched (App.activityRefreshDelay).
const defaultActivityRefreshDelay = 2 * time.Second

// defaultActivityPollInterval is the period of the background Activity
// refetch (App.activityPollInterval).
const defaultActivityPollInterval = 60 * time.Second

// activityRefreshMsg ends the debounce window a live candidate opened.
type activityRefreshMsg struct{}

// activityPollMsg is one tick of the background Activity poll. gen is
// the generation that armed it; a tick from an older one is dropped.
type activityPollMsg struct{ gen uint64 }

// fetchActivity returns the command that fetches the active
// workspace's feed with the current unread-only flag, or nil when no
// workspace is active. The result lands as ActivityListLoadedMsg.
func (a *App) fetchActivity() tea.Cmd {
	if a.activeTeamID == "" {
		return nil
	}
	activity := a.activity
	team := ids.TeamID(a.activeTeamID)
	unreadOnly := a.activityView.UnreadOnly()
	return func() tea.Msg {
		return activity.Fetch(team, activityFeedPageLimit, unreadOnly)
	}
}

// startActivityPoll starts a new background poll chain and retires any
// running one. Called whenever a workspace becomes active.
func (a *App) startActivityPoll() tea.Cmd {
	a.activityPollGen++
	return a.armActivityPoll()
}

func (a *App) armActivityPoll() tea.Cmd {
	gen := a.activityPollGen
	d := a.activityPollInterval
	if d == 0 {
		d = defaultActivityPollInterval
	}
	return tea.Tick(d, func(time.Time) tea.Msg { return activityPollMsg{gen: gen} })
}

// isActivityCandidate reports whether a live message could have created
// an Activity item for the current user: a thread reply, a message in a
// DM or group DM, or a mention. Over-inclusive on purpose (a reply in a
// thread the user does not follow still qualifies); the cost of a false
// positive is one feed fetch.
func (a *App) isActivityCandidate(m NewMessageMsg) bool {
	msg := m.Message
	if m.TeamID != "" && m.TeamID != a.activeTeamID {
		return false
	}
	if msg.IsEdited || msg.Ephemeral {
		return false
	}
	if msg.UserID != "" && msg.UserID == a.currentUserID {
		return false
	}
	if msg.ThreadTS != "" && msg.ThreadTS != msg.TS {
		return true
	}
	if mention.InText(msg.Text, a.currentUserID) {
		return true
	}
	_, chType, ok := a.channels.Lookup(ids.ChannelID(m.ChannelID))
	if ok {
		return chType == "dm" || chType == "group_dm" || chType == "app"
	}
	// Unknown conversation: Slack's IM IDs start with D.
	return len(m.ChannelID) > 0 && m.ChannelID[0] == 'D'
}

// noteActivityCandidate arms the debounced refetch for a live message
// that could have created an Activity item, unless one is already
// armed (the message joins it).
func (a *App) noteActivityCandidate(m NewMessageMsg) tea.Cmd {
	if a.activeTeamID == "" || a.activityRefreshPending || !a.isActivityCandidate(m) {
		return nil
	}
	a.activityRefreshPending = true
	d := a.activityRefreshDelay
	if d == 0 {
		d = defaultActivityRefreshDelay
	}
	return tea.Tick(d, func(time.Time) tea.Msg { return activityRefreshMsg{} })
}

// reapplyActivityReads restores the read state the user asked for on
// items whose request to Slack has not settled yet. A feed fetched
// while one is under way can still report the old state.
func (a *App) reapplyActivityReads() {
	for _, r := range a.activityReads {
		if string(r.team) == a.activeTeamID {
			a.activityView.SetItemRead(r.item.Key, r.want)
		}
	}
}

var reduceActivityRefresh reducerFunc = func(a *App, msg tea.Msg) (tea.Cmd, bool) {
	switch m := msg.(type) {
	case activityRefreshMsg:
		a.activityRefreshPending = false
		return a.fetchActivity(), true

	case activityPollMsg:
		if m.gen != a.activityPollGen {
			return nil, true
		}
		return tea.Batch(a.fetchActivity(), a.armActivityPoll()), true
	}
	return nil, false
}
