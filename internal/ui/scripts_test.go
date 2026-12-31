package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/devinthemtn/katTasks/internal/config"
	"github.com/devinthemtn/katTasks/internal/dates"
	"github.com/devinthemtn/katTasks/internal/listview"
	"github.com/devinthemtn/katTasks/internal/todo"
)

func scriptModel(t *testing.T, scripts map[string]string) Model {
	t.Helper()
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "scripts"), 0o755)
	for name, src := range scripts {
		os.WriteFile(filepath.Join(dir, "scripts", name+".lua"), []byte(src), 0o644)
	}
	todoPath := filepath.Join(dir, "todo.txt")
	os.WriteFile(todoPath, []byte("Old task\n"), 0o644)
	cfg := config.Defaults()
	cfg.Path = filepath.Join(dir, "config.toml")
	cfg.Files.Todo = todoPath
	cfg.Tasks.AddCreationDate = false
	m, err := New(cfg, Options{})
	if err != nil {
		t.Fatal(err)
	}
	mm, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	return mm.(Model)
}

func typeText(m Model, s string) Model {
	for _, r := range s {
		mm, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		m = mm.(Model)
	}
	return m
}

func press(m Model, k tea.KeyType) Model {
	mm, _ := m.Update(tea.KeyMsg{Type: k})
	return mm.(Model)
}

func TestInlineScript(t *testing.T) {
	m := scriptModel(t, map[string]string{
		"week":  "-- due in a week\nreturn 'due:2026-12-01'",
		"weird": "return 'x'",
		"empty": "return nil",
	})
	m.startAdd()
	m = typeText(m, "Pay rent /we")
	if len(m.sugg) != 2 || m.sugg[0] != "/week" {
		t.Fatalf("suggestions %v", m.sugg)
	}
	m = press(m, tea.KeyTab)
	if v := m.input.Value(); v != "Pay rent due:2026-12-01 " {
		t.Fatalf("input after tab %q", v)
	}

	// /name words left in the text run on save; ones that aren't scripts stay.
	m = typeText(m, "/empty and/or /nope")
	m = press(m, tea.KeyEnter)
	if got := m.tasks[len(m.tasks)-1].Text; got != "Pay rent due:2026-12-01 and/or /nope" {
		t.Fatalf("saved %q", got)
	}
}

func TestPaletteScript(t *testing.T) {
	m := scriptModel(t, map[string]string{
		"star": "-- star it\nkat.update('(A) ' .. kat.task.text)\nkat.add('Follow up')",
	})
	m.openPalette()
	m = typeText(m, "star")
	if it := m.palItems[m.palShown[0]]; it.name != "script:star" || it.desc != "star it" {
		t.Fatalf("top palette item %+v", it)
	}
	m = press(m, tea.KeyEnter)
	if len(m.tasks) != 2 || m.tasks[0].String() != "(A) Old task" || m.tasks[1].Text != "Follow up" {
		t.Fatalf("tasks %v %v (%s)", m.tasks[0], m.tasks[len(m.tasks)-1], m.status)
	}
	m.undoLast()
	if len(m.tasks) != 1 || m.tasks[0].String() != "Old task" {
		t.Fatalf("undo should revert the whole script: %v", m.tasks)
	}
}

func TestChooseScript(t *testing.T) {
	src := `local p = kat.choose("Priority", {"A", "B", "C"})
if not p then return nil end
local rest = kat.input:gsub("^%([A-Z]%)%s*", "")
kat.replace("(" .. p .. ") " .. rest)`
	m := scriptModel(t, map[string]string{"pri": src})

	// tab on the suggestion opens the list; a letter picks.
	m.startAdd()
	m = typeText(m, "Call mom /pri")
	m = press(m, tea.KeyTab)
	if m.choice == nil || len(m.choice.options) != 3 {
		t.Fatalf("no choice list: %v (%s)", m.choice, m.status)
	}
	m = typeText(m, "b")
	if m.choice != nil || m.input.Value() != "(B) Call mom " {
		t.Fatalf("after pick %q", m.input.Value())
	}

	// enter with /pri still in the text asks, then saves; an old priority goes.
	m = typeText(m, "/pri")
	m = press(m, tea.KeyEnter)
	if m.choice == nil || m.mode != modeAdd {
		t.Fatalf("enter should ask first (mode %v)", m.mode)
	}
	m = press(m, tea.KeyDown)
	m = press(m, tea.KeyDown)
	m = press(m, tea.KeyEnter)
	if got := m.tasks[len(m.tasks)-1].String(); m.mode != modeNormal || got != "(C) Call mom" {
		t.Fatalf("saved %q (mode %v)", got, m.mode)
	}

	// esc drops the word and leaves the rest.
	m.startAdd()
	m = typeText(m, "Walk /pri")
	m = press(m, tea.KeyTab)
	m = press(m, tea.KeyEsc)
	if m.choice != nil || m.mode != modeAdd || m.input.Value() != "Walk" {
		t.Fatalf("after esc %q mode %v", m.input.Value(), m.mode)
	}
}

func TestAlertBuiltin(t *testing.T) {
	m := scriptModel(t, nil)
	alertIn := func(task *todo.Task, d time.Duration) bool {
		if _, ok := task.Alarm(); ok {
			return false // /alert sets an alert:, not a ringing alarm:
		}
		a, ok := task.AlertTime()
		want := time.Now().Add(d)
		return ok && a.After(want.Add(-2*time.Minute)) && a.Before(want.Add(2*time.Minute))
	}

	// An empty line: tab on /alert, then p for the pomodoro.
	m.startAdd()
	m = typeText(m, "/aler")
	if len(m.sugg) == 0 || m.sugg[0] != "/alert" {
		t.Fatalf("suggestions %v", m.sugg)
	}
	m = press(m, tea.KeyTab)
	if m.choice == nil || len(m.choice.options) != 9 {
		t.Fatalf("no choice list (%s)", m.status)
	}
	m = typeText(m, "p")
	if v := m.input.Value(); !strings.HasPrefix(v, "Pomodoro done alert:") {
		t.Fatalf("after pick %q", v)
	}
	m = press(m, tea.KeyEnter)
	if got := m.tasks[len(m.tasks)-1]; !strings.HasPrefix(got.Text, "Pomodoro done alert:") || !alertIn(got, 25*time.Minute) {
		t.Fatalf("saved %q", got)
	}

	// With text, enter asks; typed minutes (with a backspace) and enter
	// set it and save.
	m.startAdd()
	m = typeText(m, "Call mum /alert")
	m = press(m, tea.KeyEnter)
	m = typeText(m, "205")
	m = press(m, tea.KeyBackspace)
	if m.choice == nil || m.choice.typed != "20" || m.inputState().Choice.Typed != "20" {
		t.Fatalf("typed %+v", m.choice)
	}
	m = press(m, tea.KeyEnter)
	got := m.tasks[len(m.tasks)-1]
	if m.mode != modeNormal || !strings.HasPrefix(got.Text, "Call mum alert:") || !alertIn(got, 20*time.Minute) {
		t.Fatalf("saved %q (mode %v)", got, m.mode)
	}

	// Nothing typed: enter picks the highlighted row (5 min), and an empty
	// line gets its text.
	m.startAdd()
	m = typeText(m, "/alert")
	m = press(m, tea.KeyEnter)
	m = press(m, tea.KeyEnter)
	if got := m.tasks[len(m.tasks)-1]; !strings.HasPrefix(got.Text, "Timer 5 min alert:") || !alertIn(got, 5*time.Minute) {
		t.Fatalf("saved %q", got)
	}
}

func TestAlertSuggestions(t *testing.T) {
	m := scriptModel(t, nil)
	m.startAdd()
	m = typeText(m, "Tea ale")
	if len(m.sugg) == 0 || m.sugg[0] != "alert:" {
		t.Fatalf("suggestions %v", m.sugg)
	}
	m = press(m, tea.KeyTab)
	if m.input.Value() != "Tea alert:" || len(m.sugg) != 8 || m.sugg[0] != "alert:5m" {
		t.Fatalf("after tab %q %v", m.input.Value(), m.sugg)
	}
	if d := m.suggDesc(); !strings.HasPrefix(d, "alert at ") {
		t.Errorf("desc %q", d)
	}

	// Typing a length of its own: it's first, and enter saves it as is.
	m = typeText(m, "3h5m")
	if len(m.sugg) == 0 || m.sugg[0] != "alert:3h5m" || !strings.Contains(m.inputState().SuggDesc, "in 3h 5m") {
		t.Fatalf("typed: %v %q", m.sugg, m.inputState().SuggDesc)
	}
	m = press(m, tea.KeyEnter)
	got := m.tasks[len(m.tasks)-1]
	a, ok := got.AlertTime()
	if want := time.Now().Add(3*time.Hour + 5*time.Minute); m.mode != modeNormal || !ok || a.Sub(want).Abs() > 2*time.Minute {
		t.Fatalf("saved %q (mode %v)", got, m.mode)
	}
}

func TestAlertReviewFixes(t *testing.T) {
	if got := alertSuggestions("alert:+5m"); len(got) != 1 || got[0] != "alert:+5m" {
		t.Errorf("alert:+5m shouldn't also list alert:5m: %v", got)
	}
	if got := alertSuggestions("alert:"); len(got) != len(alertLengths) || len(got) > 8 {
		t.Errorf("all the lengths should fit the list: %v", got)
	}
	now := time.Date(2026, 12, 9, 23, 0, 0, 0, time.Local)
	if d := alertDesc("alert:2h", now, dates.Format{}); d != "alert at Thu Dec 10 1:00, in 2h 0m" {
		t.Errorf("past midnight: %q", d)
	}

	// In the /alert list, esc first clears what's typed, then cancels.
	m := scriptModel(t, nil)
	m.startAdd()
	m = typeText(m, "Tea /alert")
	m = press(m, tea.KeyTab)
	m = typeText(m, "12")
	m = press(m, tea.KeyEsc)
	if m.choice == nil || m.choice.typed != "" {
		t.Fatalf("esc should clear the typed minutes: %+v", m.choice)
	}
	if lines := m.viewChoice(60); strings.Contains(lines[2], "1 ") {
		t.Errorf("rows shouldn't be numbered when digits type: %q", lines[2])
	}
	m = press(m, tea.KeyEsc)
	if m.choice != nil || m.input.Value() != "Tea" {
		t.Fatalf("second esc should cancel: %q", m.input.Value())
	}
}

func TestAlertOffWarning(t *testing.T) {
	m := scriptModel(t, nil)
	add := func(line string) Model {
		m.startAdd()
		m.input.SetValue(line) // typed, alarm: would open its picker
		m.submitInput()
		return m
	}
	if m = add("Tea alert:20m"); m.statusErr || m.status != "added" {
		t.Fatalf("alerts on: %q", m.status)
	}

	m.cfg.Alerts.Enabled = false
	if m = add("Tea alert:20m"); !m.statusErr || !strings.Contains(m.status, "alerts are off") {
		t.Fatalf("alerts off: %q", m.status)
	}
	if m = add("Plain"); m.statusErr {
		t.Fatalf("no alert: %q", m.status)
	}

	// Editing something else on a task whose alert: didn't change: no nagging.
	m.editing = m.tasks[len(m.tasks)-2] // the second Tea
	m.mode = modeEdit
	m.input.SetValue(m.editing.Text + " +Home")
	m.submitInput()
	if m.statusErr || m.status != "saved" {
		t.Fatalf("unchanged alert: %q", m.status)
	}

	m.cfg.Alerts.Enabled = true
	m.cfg.Alerts.Popup, m.cfg.Alerts.Sound = false, false
	if m = add("Tea alert:5m"); !strings.Contains(m.status, "popup and sound are both off") {
		t.Fatalf("silent alerts: %q", m.status)
	}

	m.cfg.Alarms.Enabled = false
	if m = add("Wake alarm:2030-01-01T0700"); !strings.Contains(m.status, "alarms are off") {
		t.Fatalf("alarms off: %q", m.status)
	}
	if m = add("Old alarm:2020-01-01T0700"); !strings.Contains(m.status, "alarms are off") {
		t.Fatalf("alarms off wins over past: %q", m.status)
	}
	m.cfg.Alarms.Enabled = true
	if m = add("Old alarm:2020-01-01T0700"); !strings.Contains(m.status, "in the past") {
		t.Fatalf("past alarm: %q", m.status)
	}
}

func TestPassedAlarmStandsOut(t *testing.T) {
	m := scriptModel(t, nil)
	now := time.Now()
	for _, line := range []string{"Tea alert:2020-01-01T0700", "Wake alarm:2020-01-01T0700"} {
		task := todo.Parse(line)
		label, past := listview.AlarmLabel(task, now, dates.Format{})
		if !past {
			t.Fatalf("%q should be past", line)
		}
		id := func(s lipgloss.Style) lipgloss.Style { return s }
		if b := m.taskBadges(task, row{gone: true}, now, id); !strings.Contains(b, m.st.overdue.Render(" "+label)) {
			t.Errorf("%q: badge %q isn't in the overdue style", line, b)
		}

		// Outlined: a bar at each end, and the row is no wider.
		got := ansi.Strip(m.renderTask(task, row{}, 60, now))
		if !strings.HasPrefix(got, "│") || !strings.HasSuffix(got, "│") || ansi.StringWidth(got) != 60 {
			t.Errorf("%q: row %q", line, got)
		}
		// The cursor keeps its own marker on the left.
		if got := ansi.Strip(m.renderTask(task, row{cursor: true, focused: true}, 60, now)); !strings.HasPrefix(got, "▌") || !strings.HasSuffix(got, "│") {
			t.Errorf("%q: cursor row %q", line, got)
		}
	}
	for _, line := range []string{"Tea alert:2099-01-01T0700", "x 2026-01-01 Tea alert:2020-01-01T0700", "Plain due:2020-01-01"} {
		if got := ansi.Strip(m.renderTask(todo.Parse(line), row{}, 60, now)); strings.Contains(got, "│") {
			t.Errorf("%q shouldn't be outlined: %q", line, got)
		}
	}
}
