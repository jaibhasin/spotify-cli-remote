package main

import (
	"testing"
	"time"
)

func TestWithinCallWindowSameDay(t *testing.T) {
	window, err := ParseCallWindow("06:30", "23:30")
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}
	loc := time.FixedZone("Test", 0)
	if !WithinCallWindow(time.Date(2024, 1, 1, 7, 0, 0, 0, loc), window, loc) {
		t.Fatalf("expected within window")
	}
	if WithinCallWindow(time.Date(2024, 1, 1, 2, 0, 0, 0, loc), window, loc) {
		t.Fatalf("expected outside window")
	}
}

func TestWithinCallWindowCrossMidnight(t *testing.T) {
	window, err := ParseCallWindow("06:30", "00:30")
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}
	loc := time.FixedZone("Test", 0)
	if !WithinCallWindow(time.Date(2024, 1, 1, 23, 45, 0, 0, loc), window, loc) {
		t.Fatalf("expected within window")
	}
	if !WithinCallWindow(time.Date(2024, 1, 2, 0, 15, 0, 0, loc), window, loc) {
		t.Fatalf("expected within window after midnight")
	}
	if WithinCallWindow(time.Date(2024, 1, 2, 2, 0, 0, 0, loc), window, loc) {
		t.Fatalf("expected outside window")
	}
}

