package todo

import (
	"math"
	"strconv"
	"time"
)

// Recurrence is a parsed rep: tag, e.g. rep:1w or rep:+2m. The tag was
// called rec: before, and rec: still works the same.
//
// Units: d (days), b (business days, Mon–Fri), w (weeks), m (months),
// y (years). A leading "+" makes the recurrence strict: the next date is
// computed from the task's current due date instead of the completion date.
type Recurrence struct {
	N      int
	Unit   byte
	Strict bool
}

// ParseRecurrence parses the value of a rep: tag.
func ParseRecurrence(v string) (Recurrence, bool) {
	var r Recurrence
	if len(v) > 0 && v[0] == '+' {
		r.Strict, v = true, v[1:]
	}
	if len(v) < 1 {
		return r, false
	}
	r.Unit = v[len(v)-1]
	switch r.Unit {
	case 'd', 'b', 'w', 'm', 'y':
	default:
		return r, false
	}
	r.N = 1
	if num := v[:len(v)-1]; num != "" {
		n, err := strconv.Atoi(num)
		if err != nil || n < 1 {
			return r, false
		}
		r.N = n
	}
	return r, true
}

// Add returns d advanced by the recurrence interval.
func (r Recurrence) Add(d time.Time) time.Time {
	switch r.Unit {
	case 'd':
		return d.AddDate(0, 0, r.N)
	case 'w':
		return d.AddDate(0, 0, 7*r.N)
	case 'm':
		return addMonths(d, r.N)
	case 'y':
		return addMonths(d, 12*r.N)
	case 'b':
		return AddBusinessDays(d, r.N)
	}
	return d
}

// AddBusinessDays returns the nth weekday (Mon–Fri) after d, or before it
// if n is negative. Any 7 days in a row hold exactly 5 weekdays, so whole
// weeks are skipped at once and only the last 1–5 weekdays are counted,
// however large n is.
func AddBusinessDays(d time.Time, n int) time.Time {
	step := 1
	if n < 0 {
		step, n = -1, -n
	}
	if n == 0 {
		return d
	}
	weeks := (n - 1) / 5
	d = d.AddDate(0, 0, step*7*weeks)
	for n -= 5 * weeks; n > 0; {
		d = d.AddDate(0, 0, step)
		if wd := d.Weekday(); wd != time.Saturday && wd != time.Sunday {
			n--
		}
	}
	return d
}

// addMonths adds months, clamping to the end of the month so that
// Jan 31 + 1m is Feb 28/29 rather than early March.
func addMonths(d time.Time, n int) time.Time {
	y, m, day := d.Date()
	first := time.Date(y, m+time.Month(n), 1, 0, 0, 0, 0, d.Location())
	last := first.AddDate(0, 1, -1).Day()
	if day > last {
		day = last
	}
	return time.Date(first.Year(), first.Month(), day, 0, 0, 0, 0, d.Location())
}

// Recurrence returns the task's rep: tag, if it has a valid one, or else its
// rec: tag, the older name for it.
func (t *Task) Recurrence() (Recurrence, bool) {
	for _, key := range []string{"rep", "rec"} {
		if v, ok := t.Tag(key); ok {
			if r, ok := ParseRecurrence(v); ok {
				return r, true
			}
		}
	}
	return Recurrence{}, false
}

// Threshold returns the t:YYYY-MM-DD date, if any: the day the task starts
// to matter.
func (t *Task) Threshold() (time.Time, bool) {
	v, ok := t.Tag("t")
	if !ok {
		return time.Time{}, false
	}
	d, err := time.ParseInLocation(DateLayout, v, time.Local)
	return d, err == nil
}

// Future reports whether the task is open with a t: date after now's day.
func (t *Task) Future(now time.Time) bool {
	d, ok := t.Threshold()
	return ok && !t.Done && d.After(Midnight(now))
}

// Next builds the follow-up task for a recurring task completed on now.
// It should be called on the task before it is completed. It returns false
// if the task has no valid rep: tag.
//
//   - With a due date, the new due date is the old one + interval (strict)
//     or the completion date + interval (normal).
//   - Without a due date, a due date of completion + interval is added.
//   - A t: threshold date keeps the same distance from the due date; if there
//     is no due date it is advanced the same way a due date would be.
//   - The new task gets today as its creation date if the original had one.
//   - A katnotes link (kn:, note:) stays on the finished task, which is the
//     one its note's task stands for; the new occurrence starts unlinked.
func (t *Task) Next(now time.Time) (*Task, bool) {
	r, ok := t.Recurrence()
	if !ok {
		return nil, false
	}
	today := Midnight(now)
	n := t.Clone()
	n.Done, n.Completed = false, time.Time{}
	n.RemoveTag("status") // a fresh occurrence isn't started
	n.RemoveTag("progress")
	n.RemoveTag("kn")
	n.RemoveTag("note")
	if !t.Created.IsZero() {
		n.Created = today
	}

	due, hasDue := t.Due()
	thr, hasThr := t.Threshold()

	base := today
	switch {
	case r.Strict && hasDue:
		base = due
	case r.Strict && hasThr:
		base = thr
	}

	switch {
	case hasDue:
		nd := r.Add(base)
		n.SetTag("due", nd.Format(DateLayout))
		if hasThr {
			gap := int(math.Round(thr.Sub(due).Hours() / 24)) // whole days, DST-safe
			n.SetTag("t", nd.AddDate(0, 0, gap).Format(DateLayout))
		}
	case hasThr:
		n.SetTag("t", r.Add(base).Format(DateLayout))
	default:
		n.SetTag("due", r.Add(base).Format(DateLayout))
	}
	t.nextAlarm(n, r, today)
	return n, true
}
