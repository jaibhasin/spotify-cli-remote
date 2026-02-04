package main

import (
	"fmt"
	"strings"
	"time"
)

type CallWindow struct {
	Start time.Duration
	End   time.Duration
}

func ParseCallWindow(start, end string) (CallWindow, error) {
	startDur, err := parseClock(start)
	if err != nil {
		return CallWindow{}, fmt.Errorf("invalid CALL_WINDOW_START: %w", err)
	}
	endDur, err := parseClock(end)
	if err != nil {
		return CallWindow{}, fmt.Errorf("invalid CALL_WINDOW_END: %w", err)
	}
	return CallWindow{Start: startDur, End: endDur}, nil
}

func parseClock(value string) (time.Duration, error) {
	value = strings.TrimSpace(value)
	t, err := time.Parse("15:04", value)
	if err != nil {
		return 0, err
	}
	return time.Duration(t.Hour())*time.Hour + time.Duration(t.Minute())*time.Minute, nil
}

func WithinCallWindow(now time.Time, window CallWindow, loc *time.Location) bool {
	local := now.In(loc)
	current := time.Duration(local.Hour())*time.Hour + time.Duration(local.Minute())*time.Minute

	if window.Start == window.End {
		return true
	}

	if window.End > window.Start {
		return current >= window.Start && current < window.End
	}

	// Window crosses midnight.
	return current >= window.Start || current < window.End
}

