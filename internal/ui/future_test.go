package ui

import (
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/devinthemtn/katTasks/internal/listview"
	"github.com/devinthemtn/katTasks/internal/todo"
)

func inDays(n int) string {
	return listview.Today(time.Now()).AddDate(0, 0, n).Format(todo.DateLayout)
}

func shown(m Model) string {
	var out []string
	for _, t := range m.visible {
		out = append(out, strings.Fields(t.Text)[0])
	}
	return strings.Join(out, " ")
}

func pressRune(m Model, k string) Model {
	m, _ = update(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)})
	return m
}

func TestFutureHidden(t *testing.T) {
	m := datesModel(t, "", nil, "Now", "Started t:"+inDays(0), "Later +Trip t:"+inDays(1)+" due:"+inDays(1))
	check := func(what, want string, hidden int) {
		t.Helper()
		_, info := m.headerParts()
		if got := shown(m); got != want || m.futureHidden() != hidden || strings.Contains(info, "future hidden") != (hidden > 0) {
			t.Errorf("%s: shows %q, %d hidden (%s); want %q, %d", what, got, m.futureHidden(), info, want, hidden)
		}
	}
	check("start", "Now Started", 1)
	if n := m.side[0].Count; n != 2 {
		t.Errorf("All tasks counts %d", n)
	}
	m = pressRune(m, "F")
	check("F", "Later Now Started", 0)
	m = pressRune(m, "F")
	check("F again", "Now Started", 1)

	m.filter = "t:future"
	m.refresh(nil)
	check("t:future", "Later", 0)
	m.filter = "later"
	m.refresh(nil)
	check("plain search", "", 1)
	m.filter = ""
	m.refresh(nil)

	// The calendar has it, and so does the list of a day opened from it.
	m = pressRune(m, "c")
	m.calDay = listview.Today(time.Now()).AddDate(0, 0, 1)
	cm := m.calendarMonth()
	if n := len(cm.days[cm.selected].tasks); n != 1 {
		t.Errorf("calendar day has %d tasks", n)
	}
	m, _ = update(m, tea.KeyMsg{Type: tea.KeyEnter})
	check("calendar day", "Later", 0)
	m.filter = ""
	m.toggleAgenda()
	m.agendaGoTo(listview.Today(time.Now()).AddDate(0, 0, 1))
	check("agenda", "Later", 0)
	m.toggleAgenda()
	check("agenda closed", "Now Started", 1)
}

// A task that's hidden as soon as it's saved says so.
func TestFutureSavedStatus(t *testing.T) {
	m := datesModel(t, "", nil, "Bill due:"+inDays(0)+" t:"+inDays(-2)+" rep:+1w")
	m = pressRune(m, "x")
	if !strings.Contains(m.status, "next due") || !strings.Contains(m.status, "hidden until") || len(m.visible) != 0 {
		t.Errorf("repeat: %q, shows %q", m.status, shown(m))
	}
	m.startAdd()
	m, _ = enter(typeText(m, "Passport t:+3d"))
	if got := m.tasks[len(m.tasks)-1].String(); got != "Passport t:"+inDays(3) {
		t.Errorf("saved %q", got)
	}
	if !strings.Contains(m.status, "added — hidden until") || !strings.Contains(m.status, "(F shows it)") {
		t.Errorf("status %q", m.status)
	}
}

// Tasks hidden until today appear once the day has come.
func TestFutureAppearsAfterMidnight(t *testing.T) {
	m := datesModel(t, "", nil, "Later t:"+inDays(0))
	m.visible, m.shownDay = nil, m.shownDay.AddDate(0, 0, -1)
	m.watched(watchMsg{m.watchSeq})
	if shown(m) != "Later" {
		t.Errorf("shows %q", shown(m))
	}
}
