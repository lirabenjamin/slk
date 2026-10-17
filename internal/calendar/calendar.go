// Package calendar holds the read-only calendar indicator's pure logic:
// the event values a calendar source produces, which of them is on now
// and which is next, and the status-bar text for that pair.
//
// It does no I/O. Fetching lives in cmd/slk (calendar.go), which owns
// the source and the refresh loop; the status bar only formats what it
// is handed, so this package is safe for internal/ui to import.
package calendar

import (
	"fmt"
	"time"

	"github.com/charmbracelet/x/ansi"
)

// Event is one calendar entry as a source reports it. A source drops
// events it knows the user declined; Declined is kept for sources that
// report it instead, and Pick skips both those and all-day events.
type Event struct {
	Title    string    `json:"title"`
	Start    time.Time `json:"start"`
	End      time.Time `json:"end"`
	AllDay   bool      `json:"all_day"`
	Declined bool      `json:"declined"`
}

// Pick returns the event on now (Start <= now < End) and the first one
// starting after now; either is nil when there is none. With several
// events on at once, the one that started last wins (the meeting just
// joined, not the long block it sits inside), then the one ending first.
// Ties on the next event break on end time, then title, so the choice
// does not depend on the order the source returned them in.
func Pick(events []Event, now time.Time) (current, next *Event) {
	for i := range events {
		e := &events[i]
		if e.AllDay || e.Declined || e.End.Before(e.Start) {
			continue
		}
		switch {
		case !e.Start.After(now) && now.Before(e.End):
			if current == nil || e.Start.After(current.Start) ||
				e.Start.Equal(current.Start) && e.End.Before(current.End) {
				current = e
			}
		case e.Start.After(now):
			if next == nil || less(e, next) {
				next = e
			}
		}
	}
	return current, next
}

func less(a, b *Event) bool {
	if !a.Start.Equal(b.Start) {
		return a.Start.Before(b.Start)
	}
	if !a.End.Equal(b.End) {
		return a.End.Before(b.End)
	}
	return a.Title < b.Title
}

// minTitle is the narrowest a title is cut to before Format gives up on
// the "Next" half: below this a title stops being recognizable.
const minTitle = 6

// sep joins the "Now" and "Next" halves.
const sep = " · "

// Format renders the indicator for current and next in at most width
// cells, e.g. "Now: Lab mtg (–2:30p) · Next: 3:00p Angela/Lyle 1:1".
// now decides whether the next event needs a weekday ("Next: Fri
// 9:00a …"). Titles are shortened with "…" to fit; when both halves
// cannot fit with a readable title, "Next" is dropped, and "" means
// nothing fits (or there is nothing to show).
func Format(current, next *Event, now time.Time, width int) string {
	// Times show in now's zone: a source may report them in UTC.
	var curHalf, nextHalf string // the halves without their titles
	if current != nil {
		curHalf = " (–" + clock(current.End.In(now.Location())) + ")"
	}
	if next != nil {
		start := next.Start.In(now.Location())
		when := clock(start)
		if !sameDay(start, now) {
			when = start.Format("Mon") + " " + when
		}
		nextHalf = "Next: " + when + " "
	}
	render := func(cur, nxt *Event) (string, bool) {
		fixed := 0
		var curT, nxtT string
		if cur != nil {
			fixed += ansi.StringWidth("Now: " + curHalf)
			curT = cur.Title
		}
		if nxt != nil {
			fixed += ansi.StringWidth(nextHalf)
			nxtT = nxt.Title
		}
		if cur != nil && nxt != nil {
			fixed += ansi.StringWidth(sep)
		}
		curT, nxtT, ok := fitTitles(curT, nxtT, cur != nil, nxt != nil, width-fixed)
		if !ok {
			return "", false
		}
		var s string
		if cur != nil {
			s = "Now: " + curT + curHalf
		}
		if nxt != nil {
			if s != "" {
				s += sep
			}
			s += nextHalf + nxtT
		}
		return s, true
	}
	if current == nil && next == nil {
		return ""
	}
	if s, ok := render(current, next); ok {
		return s
	}
	if current != nil && next != nil {
		if s, ok := render(current, nil); ok {
			return s
		}
	}
	return ""
}

// fitTitles cuts the present titles so their widths sum to at most
// budget, splitting the room evenly and handing a short title's unused
// share to the other. ok is false when a present title would fall
// below minTitle cells (or its full width, if shorter).
func fitTitles(a, b string, hasA, hasB bool, budget int) (string, string, bool) {
	wa, wb := ansi.StringWidth(a), ansi.StringWidth(b)
	if wa+wb <= budget {
		return a, b, true
	}
	shareA, shareB := budget, 0
	if hasA && hasB {
		shareA = budget / 2
		shareB = budget - shareA
		if wa < shareA {
			shareB += shareA - wa
			shareA = wa
		} else if wb < shareB {
			shareA += shareB - wb
			shareB = wb
		}
	} else if hasB {
		shareA, shareB = 0, budget
	}
	if hasA && shareA < min(wa, minTitle) || hasB && shareB < min(wb, minTitle) {
		return "", "", false
	}
	return ansi.Truncate(a, shareA, "…"), ansi.Truncate(b, shareB, "…"), true
}

// clock is the compact 12-hour time the indicator uses: "2:30p", "11:00a".
func clock(t time.Time) string {
	suffix := "a"
	if t.Hour() >= 12 {
		suffix = "p"
	}
	return fmt.Sprintf("%d:%02d%s", (t.Hour()+11)%12+1, t.Minute(), suffix)
}

// sameDay reports whether a and b fall on the same date in a's zone.
func sameDay(a, b time.Time) bool {
	ay, am, ad := a.Date()
	by, bm, bd := b.In(a.Location()).Date()
	return ay == by && am == bm && ad == bd
}
