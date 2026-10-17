// cmd/slk/calendar.go
//
// The read-only calendar indicator's source and refresh loop. The loop
// owns the event cache: it refetches every calendarRefetch (and when the
// day turns), re-picks the current/next pair from the cache at every
// minute boundary so the bar ticks over without a fetch, and hands the
// pair to the UI as ui.CalendarMsg. It runs on its own goroutine, so a
// slow source (or the helper's first compile) never blocks the UI.
//
// slk never writes to the calendar: the sources below only list events.
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/gammons/slk/internal/calendar"
	"github.com/gammons/slk/internal/config"
	"github.com/gammons/slk/internal/debuglog"
	"github.com/gammons/slk/internal/ui"
)

// calendarRefetch is how often the loop asks the source again.
const calendarRefetch = 5 * time.Minute

// calendarFetchTimeout bounds one fetch. The first EventKit fetch also
// compiles the helper, which takes tens of seconds.
const calendarFetchTimeout = 3 * time.Minute

// calendarSource lists the events overlapping [from, to). Swap it to
// change where the indicator reads from.
type calendarSource func(ctx context.Context, from, to time.Time) ([]calendar.Event, error)

// newCalendarSource picks the configured source: the user's command, or
// on macOS the built-in EventKit helper. Nil when the indicator is off
// or the platform has no built-in source.
func newCalendarSource(cfg config.Calendar, cacheDir string) calendarSource {
	switch {
	case !cfg.Enabled:
		return nil
	case cfg.Command != "":
		return commandCalendarSource(cfg.Command)
	case runtime.GOOS == "darwin":
		return eventKitCalendarSource(filepath.Join(cacheDir, "calendar"), cfg.Calendars)
	}
	return nil
}

// commandCalendarSource runs command via `sh -c` with the window in
// $SLK_CAL_FROM / $SLK_CAL_TO and parses the JSON array it prints.
func commandCalendarSource(command string) calendarSource {
	return func(ctx context.Context, from, to time.Time) ([]calendar.Event, error) {
		cmd := exec.CommandContext(ctx, "sh", "-c", command)
		cmd.Env = append(os.Environ(),
			"SLK_CAL_FROM="+from.Format(time.RFC3339),
			"SLK_CAL_TO="+to.Format(time.RFC3339))
		return runCalendarCommand(cmd)
	}
}

//go:embed calendar_eventkit.swift
var eventKitHelperSource []byte

// eventKitCalendarSource reads the macOS calendar store (the accounts
// Calendar.app syncs) through a small Swift helper, compiled with swiftc
// into dir on first use and reused until its source changes. calendars
// filters by calendar or account title; empty reads all.
func eventKitCalendarSource(dir string, calendars []string) calendarSource {
	return func(ctx context.Context, from, to time.Time) ([]calendar.Event, error) {
		bin, err := eventKitHelper(ctx, dir)
		if err != nil {
			return nil, err
		}
		args := []string{"--from", from.Format(time.RFC3339), "--to", to.Format(time.RFC3339)}
		for _, c := range calendars {
			args = append(args, "--calendar", c)
		}
		return runCalendarCommand(exec.CommandContext(ctx, bin, args...))
	}
}

// eventKitHelper returns the compiled helper's path, compiling it when
// no binary for this source exists yet. The name carries the source's
// hash, so an updated helper is rebuilt rather than reused.
func eventKitHelper(ctx context.Context, dir string) (string, error) {
	sum := sha256.Sum256(eventKitHelperSource)
	bin := filepath.Join(dir, "slk-cal-"+hex.EncodeToString(sum[:6]))
	if _, err := os.Stat(bin); err == nil {
		return bin, nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	src := filepath.Join(dir, "slk-cal.swift")
	if err := os.WriteFile(src, eventKitHelperSource, 0o644); err != nil {
		return "", err
	}
	defer os.Remove(src)
	// Build to a temp name and rename, so a compile cut short never
	// leaves a half-written binary under the final name.
	tmp := bin + ".tmp"
	out, err := exec.CommandContext(ctx, "swiftc", "-O", "-o", tmp, src).CombinedOutput()
	if err != nil {
		os.Remove(tmp)
		return "", fmt.Errorf("compile calendar helper: %w: %s", err, bytes.TrimSpace(out))
	}
	return bin, os.Rename(tmp, bin)
}

// runCalendarCommand runs cmd and decodes its stdout as a JSON array of
// calendar.Event.
func runCalendarCommand(cmd *exec.Cmd) ([]calendar.Event, error) {
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("%w: %s", err, bytes.TrimSpace(stderr.Bytes()))
	}
	var events []calendar.Event
	if err := json.Unmarshal(out, &events); err != nil {
		return nil, fmt.Errorf("calendar source output: %w", err)
	}
	return events, nil
}

// calendarWindow is the span the loop fetches: today and tomorrow, so
// late in the day "Next" can still show tomorrow's first event.
func calendarWindow(now time.Time) (from, to time.Time) {
	y, m, d := now.Date()
	from = time.Date(y, m, d, 0, 0, 0, 0, now.Location())
	return from, from.AddDate(0, 0, 2)
}

// runCalendar is the refresh loop; it returns when ctx is done. send is
// p.Send. A failed fetch keeps the last good cache; with none, the bar
// shows "cal: unavailable".
func runCalendar(ctx context.Context, src calendarSource, send func(tea.Msg)) {
	var (
		events    []calendar.Event
		fetchedAt time.Time
		haveCache bool
	)
	for {
		now := time.Now()
		if !haveCache || now.Sub(fetchedAt) >= calendarRefetch || !sameDate(now, fetchedAt) {
			from, to := calendarWindow(now)
			fctx, cancel := context.WithTimeout(ctx, calendarFetchTimeout)
			got, err := src(fctx, from, to)
			cancel()
			if ctx.Err() != nil {
				return
			}
			fetchedAt = now
			if err != nil {
				debuglog.General("[calendar] fetch failed: %v", err)
			} else {
				events, haveCache = got, true
			}
			now = time.Now()
		}
		send(calendarMsg(events, now, !haveCache))

		// Wake just after the next minute boundary, so an event that
		// starts at 3:00 shows as current at 3:00, not up to a minute late.
		wait := now.Truncate(time.Minute).Add(time.Minute + time.Second).Sub(now)
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
	}
}

// calendarMsg picks the pair at now and copies it out of the cache, so
// the UI never shares memory with the loop.
func calendarMsg(events []calendar.Event, now time.Time, unavailable bool) ui.CalendarMsg {
	cur, next := calendar.Pick(events, now)
	return ui.CalendarMsg{Current: copyEvent(cur), Next: copyEvent(next), Now: now, Unavailable: unavailable}
}

func copyEvent(e *calendar.Event) *calendar.Event {
	if e == nil {
		return nil
	}
	c := *e
	return &c
}

func sameDate(a, b time.Time) bool {
	ay, am, ad := a.Date()
	by, bm, bd := b.Date()
	return ay == by && am == bm && ad == bd
}
