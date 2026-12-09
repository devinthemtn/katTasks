package todo

import (
	"testing"
	"time"
)

func TestParseAlarm(t *testing.T) {
	want := time.Date(2026, 12, 1, 7, 30, 0, 0, time.Local)
	// The colon-free form katTasks writes, and the colon form written before.
	for _, v := range []string{"2026-12-01T0730", "2026-12-01T730", "2026-12-01T07:30", "2026-12-01T7:30", "2026-12-01T7:30am"} {
		if a, ok := ParseAlarm(v); !ok || !a.Equal(want) {
			t.Errorf("%q: %v %v", v, a, ok)
		}
	}
	for _, v := range []string{"7:30", "2026-12-01", "2026-12-01T25:00", "2026-12-01T", "tomorrow"} {
		if _, ok := ParseAlarm(v); ok {
			t.Errorf("%q parsed", v)
		}
	}
	if FormatAlarm(want) != "2026-12-01T0730" {
		t.Error(FormatAlarm(want))
	}
}

func TestNextMovesAlarm(t *testing.T) {
	now := time.Date(2026, 12, 3, 10, 0, 0, 0, time.Local)
	cases := map[string]string{
		// With due: it keeps its distance from the due date (a day before).
		"Rent due:2026-12-01 rec:+1m alarm:2026-11-30T0900": "2026-12-31T0900",
		// Without due: strict moves from the alarm, plain from today.
		"Stretch rec:+1w alarm:2026-12-01T0700": "2026-12-08T0700",
		// Written with a colon before; the next copy uses the new form.
		"Water plants rec:3d alarm:2026-12-01T18:15": "2026-12-06T1815",
	}
	for line, want := range cases {
		n, ok := Parse(line).Next(now)
		if !ok {
			t.Fatalf("%q: no next", line)
		}
		if got, _ := n.Tag("alarm"); got != want {
			t.Errorf("%q: next alarm %s, want %s", line, got, want)
		}
	}
}

func TestParseIn(t *testing.T) {
	for in, want := range map[string]time.Duration{
		"25m": 25 * time.Minute, "+1h30m": 90 * time.Minute, "90": 90 * time.Minute,
		"+5": 5 * time.Minute, "45s": 45 * time.Second,
	} {
		if d, ok := ParseIn(in); !ok || d != want {
			t.Errorf("ParseIn(%q) = %v %v, want %v", in, d, ok, want)
		}
	}
	for _, in := range []string{"", "+", "0", "-5m", "3d", "soon", "+0m"} {
		if d, ok := ParseIn(in); ok {
			t.Errorf("ParseIn(%q) = %v, want no", in, d)
		}
	}
}

func TestAlertTag(t *testing.T) {
	now := time.Date(2026, 12, 9, 15, 0, 0, 0, time.Local)
	task := NewTask("Tea alert:2026-12-09T15:20", now, false)
	if task.Text != "Tea alert:2026-12-09T1520" {
		t.Fatalf("normalized %q", task.Text)
	}
	if a, ok := task.AlertTime(); !ok || !a.Equal(now.Add(20*time.Minute)) {
		t.Fatalf("AlertTime %v %v", a, ok)
	}
	if _, ok := task.Alarm(); ok {
		t.Error("an alert: isn't an alarm:")
	}
	if !IsAlarmTag("alert:2026-12-09T1520") || IsAlarmTag("alert:soon") {
		t.Error("IsAlarmTag")
	}
}

func TestAlertIn(t *testing.T) {
	now := time.Date(2026, 12, 9, 15, 0, 20, 0, time.Local)
	for in, want := range map[string]string{
		"Tea alert:3h5m":            "Tea alert:2026-12-09T1805",
		"Tea alert:+20m +Home":      "Tea alert:2026-12-09T1520 +Home",
		"Tea alert:90":              "Tea alert:2026-12-09T1630",
		"Tea alert: 20m soon":       "Tea alert:2026-12-09T1520 soon",
		"Tea alert: later":          "Tea alert: later",
		"Tea alert:2026-12-10T0900": "Tea alert:2026-12-10T0900",
		"Tea alert:soon  two":       "Tea alert:soon  two",
	} {
		if got := NewTask(in, now, false).Text; got != want {
			t.Errorf("%q → %q, want %q", in, got, want)
		}
	}
}

func TestParseInLimits(t *testing.T) {
	for _, in := range []string{"999999999999", "527041", "8785h", "10000000h"} {
		if d, ok := ParseIn(in); ok {
			t.Errorf("ParseIn(%q) = %v, want no (over a year, or overflowing)", in, d)
		}
	}
	if d, ok := ParseIn("527040"); !ok || d != 366*24*time.Hour {
		t.Errorf("a year of minutes: %v %v", d, ok)
	}
	now := time.Date(2026, 12, 9, 15, 0, 0, 0, time.Local)
	if got := NewTask("Buy alert: 5 apples", now, false).Text; got != "Buy alert: 5 apples" {
		t.Errorf("a spaced bare number should stay text: %q", got)
	}
}
