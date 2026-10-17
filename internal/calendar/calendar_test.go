package calendar

import (
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
)

// day is pinned to a fixed zone so the tests do not depend on the machine's.
var day = time.Date(2026, 10, 16, 0, 0, 0, 0, time.FixedZone("EDT", -4*3600))

func at(h, m int) time.Time {
	return day.Add(time.Duration(h)*time.Hour + time.Duration(m)*time.Minute)
}

func ev(title string, sh, sm, eh, em int) Event {
	return Event{Title: title, Start: at(sh, sm), End: at(eh, em)}
}

func title(e *Event) string {
	if e == nil {
		return "<nil>"
	}
	return e.Title
}

func TestPick(t *testing.T) {
	allDay := Event{Title: "Holiday", Start: day, End: day.Add(24 * time.Hour), AllDay: true}
	declined := ev("Declined", 14, 0, 15, 0)
	declined.Declined = true
	cases := []struct {
		name          string
		events        []Event
		now           time.Time
		wantCur, want string
	}{
		{
			name:    "current and next",
			events:  []Event{ev("Lab mtg", 14, 0, 14, 30), ev("1:1", 15, 0, 15, 30)},
			now:     at(14, 10),
			wantCur: "Lab mtg", want: "1:1",
		},
		{
			name:    "overlap: the later start wins",
			events:  []Event{ev("Focus block", 13, 0, 17, 0), ev("Standup", 14, 0, 14, 15), ev("Later", 16, 0, 16, 30)},
			now:     at(14, 5),
			wantCur: "Standup", want: "Later",
		},
		{
			name:    "overlap, same start: the earlier end wins",
			events:  []Event{ev("Long", 14, 0, 16, 0), ev("Short", 14, 0, 14, 30)},
			now:     at(14, 5),
			wantCur: "Short", want: "<nil>",
		},
		{
			name:    "no current event",
			events:  []Event{ev("Earlier", 9, 0, 10, 0), ev("Next", 15, 0, 16, 0), ev("After", 17, 0, 18, 0)},
			now:     at(12, 0),
			wantCur: "<nil>", want: "Next",
		},
		{
			name:    "no next event",
			events:  []Event{ev("Last", 16, 0, 17, 0)},
			now:     at(16, 30),
			wantCur: "Last", want: "<nil>",
		},
		{
			name:    "end is exclusive, start inclusive",
			events:  []Event{ev("A", 14, 0, 15, 0), ev("B", 15, 0, 16, 0)},
			now:     at(15, 0),
			wantCur: "B", want: "<nil>",
		},
		{
			name:    "all-day and declined skipped",
			events:  []Event{allDay, declined, ev("Real", 16, 0, 17, 0)},
			now:     at(14, 30),
			wantCur: "<nil>", want: "Real",
		},
		{
			name:    "next ties break on end, independent of input order",
			events:  []Event{ev("Long", 15, 0, 16, 0), ev("Short", 15, 0, 15, 15)},
			now:     at(14, 0),
			wantCur: "<nil>", want: "Short",
		},
		{
			name:    "nothing",
			events:  nil,
			now:     at(12, 0),
			wantCur: "<nil>", want: "<nil>",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			cur, next := Pick(c.events, c.now)
			if title(cur) != c.wantCur || title(next) != c.want {
				t.Errorf("Pick = (%s, %s), want (%s, %s)", title(cur), title(next), c.wantCur, c.want)
			}
		})
	}
}

func TestFormat(t *testing.T) {
	lab := ev("Lab mtg", 14, 0, 14, 30)
	oneOnOne := ev("Angela/Lyle 1:1", 15, 0, 15, 30)
	tomorrow := Event{Title: "Coffee", Start: at(33, 0), End: at(34, 0)}
	// A source reporting UTC: 9:00a EDT tomorrow is 1:00p UTC.
	tomorrowUTC := Event{Title: "Coffee", Start: at(33, 0).UTC(), End: at(34, 0).UTC()}
	labUTC := Event{Title: "Lab mtg", Start: lab.Start.UTC(), End: lab.End.UTC()}
	now := at(14, 10)
	cases := []struct {
		name      string
		cur, next *Event
		width     int
		want      string
	}{
		{"both", &lab, &oneOnOne, 80, "Now: Lab mtg (–2:30p) · Next: 3:00p Angela/Lyle 1:1"},
		{"current only", &lab, nil, 80, "Now: Lab mtg (–2:30p)"},
		{"next only", nil, &oneOnOne, 80, "Next: 3:00p Angela/Lyle 1:1"},
		{"next on another day gets a weekday", nil, &tomorrow, 80, "Next: Sat 9:00a Coffee"},
		{"UTC times show in now's zone", &labUTC, &tomorrowUTC, 80, "Now: Lab mtg (–2:30p) · Next: Sat 9:00a Coffee"},
		{"nothing", nil, nil, 80, ""},
		{"long title cut to fit", &lab, &oneOnOne, 46, "Now: Lab mtg (–2:30p) · Next: 3:00p Angela/Ly…"},
		{"too narrow for both drops Next", &lab, &oneOnOne, 30, "Now: Lab mtg (–2:30p)"},
		{"too narrow for anything", &lab, &oneOnOne, 12, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := Format(c.cur, c.next, now, c.width)
			if got != c.want {
				t.Errorf("Format = %q, want %q", got, c.want)
			}
			if w := ansi.StringWidth(got); w > c.width {
				t.Errorf("width %d > %d", w, c.width)
			}
		})
	}
}

func TestClock(t *testing.T) {
	for in, want := range map[time.Time]string{
		at(0, 5):   "12:05a",
		at(9, 0):   "9:00a",
		at(12, 0):  "12:00p",
		at(14, 30): "2:30p",
	} {
		if got := clock(in); got != want {
			t.Errorf("clock(%v) = %q, want %q", in, got, want)
		}
	}
}
