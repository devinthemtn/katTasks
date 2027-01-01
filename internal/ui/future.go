package ui

import (
	"time"

	"github.com/devinthemtn/katTasks/internal/listview"
	"github.com/devinthemtn/katTasks/internal/todo"
)

// A task with a t: date still to come is left out of the list until that
// day (view.hide_future, toggle_show_future). The calendar and agenda are
// for looking ahead, so they always show it.

// hide is which tasks the list (or the agenda, in its place) leaves out.
func (m *Model) hide() listview.Hide {
	return listview.Hide{Done: m.hideDone, Future: m.hideFuture && !m.agenda}
}

// futureHidden is how many tasks are hidden until their t: date.
func (m *Model) futureHidden() int {
	if m.calendar || !m.hide().HidesFuture(m.currentEntry(), m.q) {
		return 0
	}
	n, now := 0, time.Now()
	for _, t := range m.tasks {
		if t.Future(now) {
			n++
		}
	}
	return n
}

func (m *Model) toggleFuture() {
	m.hideFuture = !m.hideFuture
	m.refresh(nil)
	switch {
	case !m.hideFuture:
		m.setStatus("showing tasks before their t: date")
	case m.calendar || m.agenda:
		m.setStatus("hiding tasks until their t: date in the list; they always show here")
	default:
		m.setStatus("hiding tasks until their t: date")
	}
}

// hiddenUntil ends a message about t, just saved, if the list hides it for
// now: otherwise it would seem to have vanished.
func (m *Model) hiddenUntil(t *todo.Task) string {
	d, _ := t.Threshold()
	if !t.Future(time.Now()) || m.calendar || !m.hide().HidesFuture(m.currentEntry(), m.q) {
		return ""
	}
	s := " — hidden until " + m.longDate(d)
	if ks := m.km.keysFor("toggle_show_future"); len(ks) > 0 {
		s += " (" + ks[0] + " shows it)"
	}
	return s
}
