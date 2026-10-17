package main

import (
	"context"
	"testing"
	"time"
)

func TestCommandCalendarSource(t *testing.T) {
	src := commandCalendarSource(`printf '[{"title":"%s","start":"2026-10-16T14:00:00-04:00","end":"2026-10-16T14:30:00-04:00"},{"title":"Holiday","start":"2026-10-16T00:00:00-04:00","end":"2026-10-17T00:00:00-04:00","all_day":true}]' "$SLK_CAL_FROM"`)
	from := time.Date(2026, 10, 16, 0, 0, 0, 0, time.UTC)
	events, err := src(context.Background(), from, from.AddDate(0, 0, 2))
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 2 || events[0].Title != from.Format(time.RFC3339) || !events[1].AllDay {
		t.Fatalf("events = %+v", events)
	}
	if got := events[0].End.Sub(events[0].Start); got != 30*time.Minute {
		t.Errorf("duration = %v", got)
	}
}

func TestCommandCalendarSourceFailure(t *testing.T) {
	for _, cmd := range []string{"echo boom >&2; exit 1", "echo not json"} {
		if _, err := commandCalendarSource(cmd)(context.Background(), time.Now(), time.Now()); err == nil {
			t.Errorf("%q: no error", cmd)
		}
	}
}

func TestCalendarWindow(t *testing.T) {
	now := time.Date(2026, 10, 16, 22, 15, 0, 0, time.Local)
	from, to := calendarWindow(now)
	if !from.Equal(time.Date(2026, 10, 16, 0, 0, 0, 0, time.Local)) || !to.Equal(time.Date(2026, 10, 18, 0, 0, 0, 0, time.Local)) {
		t.Errorf("window = %v .. %v", from, to)
	}
}
