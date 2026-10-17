// internal/ui/reducer_calendar.go
//
// Reducer for the read-only calendar indicator in the status bar.
// cmd/slk owns the source, the 2-minute refetch and the once-a-minute
// re-pick from its cache (cmd/slk/calendar.go); the UI only shows the
// pair it is handed, so this file does no I/O and keeps no timers.
package ui

import (
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/gammons/slk/internal/calendar"
)

// CalendarMsg carries the event on now and the next one, picked at Now
// by calendar.Pick. Unavailable means the source failed with nothing
// cached; the bar shows a dim "cal: unavailable". The events are the
// UI's from here on: the sender passes copies.
type CalendarMsg struct {
	Current, Next *calendar.Event
	Now           time.Time
	Unavailable   bool
}

var reduceCalendar reducerFunc = func(a *App, msg tea.Msg) (tea.Cmd, bool) {
	m, ok := msg.(CalendarMsg)
	if !ok {
		return nil, false
	}
	a.statusbar.SetCalendar(m.Current, m.Next, m.Now, m.Unavailable)
	return nil, true
}
