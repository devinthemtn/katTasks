package todo

import (
	"math"
	"strconv"
	"strings"
	"time"
)

// An alarm: tag rings an alarm at a date and time: alarm:2026-12-01T0730,
// without a colon in the time as todo.txt asks of tag values. due: stays a
// plain date.

// ParseAlarm reads an alarm: value: a date, T, and a time as an at: tag
// takes it (0730, 730, 7pm; and 07:30 as written before).
func ParseAlarm(v string) (time.Time, bool) {
	date, clock, ok := strings.Cut(v, "T")
	if !ok {
		return time.Time{}, false
	}
	d, err := time.ParseInLocation(DateLayout, date, time.Local)
	if err != nil {
		return time.Time{}, false
	}
	min, ok := ParseClock(clock, true)
	if !ok {
		return time.Time{}, false
	}
	return d.Add(time.Duration(min) * time.Minute), true
}

// maxIn is the longest ParseIn takes, which also keeps a bare number of
// minutes from overflowing.
const maxIn = 366 * 24 * time.Hour

// ParseIn reads how long from now: a duration like 25m, 1h or 1h30m, with
// or without a leading +, or a bare number of minutes. It must be ahead,
// and at most a year.
func ParseIn(v string) (time.Duration, bool) {
	v = strings.TrimPrefix(strings.TrimSpace(v), "+")
	if n, err := strconv.Atoi(v); err == nil {
		if n <= 0 || n > int(maxIn/time.Minute) {
			return 0, false
		}
		return time.Duration(n) * time.Minute, true
	}
	d, err := time.ParseDuration(v)
	return d, err == nil && d > 0 && d <= maxIn
}

// FormatAlarm writes an alarm: value: 2026-12-01T0730.
func FormatAlarm(t time.Time) string { return t.Format("2006-01-02T1504") }

// An alert: tag, written like alarm:, is a one-time alert at that date and
// time: a notification and the short alert sound, rather than an alarm's
// ring. /alert sets one.

// IsAlarmTag reports whether word is an alarm: or alert: tag that Alarm or
// AlertTime reads, so a row can show it as a badge instead.
func IsAlarmTag(word string) bool {
	k, v, ok := splitTag(word)
	if !ok || (k != "alarm" && k != "alert") {
		return false
	}
	_, ok = ParseAlarm(v)
	return ok
}

// Alarm returns the task's alarm: date and time, if it has a valid one.
func (t *Task) Alarm() (time.Time, bool) { return t.timeTag("alarm") }

// AlertTime returns the task's alert: date and time, if it has a valid one.
func (t *Task) AlertTime() (time.Time, bool) { return t.timeTag("alert") }

func (t *Task) timeTag(key string) (time.Time, bool) {
	v, ok := t.Tag(key)
	if !ok {
		return time.Time{}, false
	}
	return ParseAlarm(v)
}

// nextAlarm moves the next occurrence's alarm along with it: the same
// number of days from the new due date as it was from the old one, at the
// same time of day. Without a due date it moves by the recurrence, from the
// alarm's own day when strict and from today otherwise. An alert: moves
// the same way.
func (t *Task) nextAlarm(n *Task, r Recurrence, today time.Time) {
	for _, key := range []string{"alarm", "alert"} {
		t.nextTimeTag(key, n, r, today)
	}
}

func (t *Task) nextTimeTag(key string, n *Task, r Recurrence, today time.Time) {
	a, ok := t.timeTag(key)
	if !ok {
		return
	}
	day := Midnight(a)
	if due, hasDue := t.Due(); hasDue {
		if nd, ok := n.Due(); ok {
			gap := int(math.Round(day.Sub(due).Hours() / 24))
			day = nd.AddDate(0, 0, gap)
		}
	} else if r.Strict {
		day = r.Add(day)
	} else {
		day = r.Add(today)
	}
	na := time.Date(day.Year(), day.Month(), day.Day(), a.Hour(), a.Minute(), 0, 0, time.Local)
	n.SetTag(key, FormatAlarm(na))
}
