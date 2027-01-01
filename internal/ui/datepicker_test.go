package ui

import (
	"os"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/devinthemtn/katTasks/internal/config"
	"github.com/devinthemtn/katTasks/internal/dates"
	"github.com/devinthemtn/katTasks/internal/todo"
)

func datesModel(t *testing.T, pattern string, scripts map[string]string, lines ...string) Model {
	t.Helper()
	m := scriptModel(t, scripts)
	// TodoFile too, so reloading the settings can't open the real ~/todo.txt.
	m.opts.ConfigPath, m.opts.TodoFile = m.cfg.Path, m.cfg.Files.Todo
	os.WriteFile(m.cfg.Files.Todo, []byte(strings.Join(lines, "\n")+"\n"), 0o644)
	if err := m.load(); err != nil {
		t.Fatal(err)
	}
	f, err := dates.New(pattern)
	if err != nil {
		t.Fatal(err)
	}
	m.useDates(f)
	return m
}

func todoFile(t *testing.T, m Model) string {
	t.Helper()
	b, err := os.ReadFile(m.cfg.Files.Todo)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestDateFormatAddAndEdit(t *testing.T) {
	const line = "(A) 2026-11-18 Pay rent due:2030-12-01 t:2030-11-01 alarm:2030-12-01T0730"
	m := datesModel(t, "MM/DD/YYYY", nil, line)
	m.hideFuture = false // its t: date is to come
	m.refresh(nil)
	m = keyPress(m, "e")
	if v, want := m.input.Value(), "(A) 11/18/2026 Pay rent due:12/01/2030 t:11/01/2030 alarm:12/01/2030T0730"; v != want {
		t.Fatalf("editing %q, want %q", v, want)
	}
	m = keyPress(m, "enter")
	if got := todoFile(t, m); got != line+"\n" {
		t.Fatalf("unchanged edit wrote %q", got)
	}
	m = typeText(keyPress(m, "e"), " +Home")
	m = keyPress(m, "enter", "esc")
	if got := todoFile(t, m); got != line+" +Home\n" {
		t.Fatalf("edit wrote %q", got)
	}

	// The leading date of a new task is its text, as any other words are.
	m = keyPress(typeText(keyPress(m, "a"), "12/31/2030 party due:1/5/2031"), "enter")
	if got := todoFile(t, m); !strings.HasSuffix(got, "\n12/31/2030 party due:2031-01-05\n") {
		t.Fatalf("add wrote %q", got)
	}
	m = keyPress(typeText(keyPress(m, "a"), "Oops due:31/12/2030"), "enter")
	if !m.statusErr || !strings.Contains(m.status, "isn't a date (MM/DD/YYYY)") {
		t.Errorf("no warning: %q", m.status)
	}
}

func TestDateFormatPickersAndRows(t *testing.T) {
	m := datesModel(t, "D MMM YYYY", nil, "Rent due:2090-12-01 t:2090-11-01", "Tea alarm:2090-10-31T0730")
	m.hideFuture = false // Rent's t: date is to come
	m.refresh(nil)
	v := m.View()
	for _, want := range []string{"1 Dec 2090", "t:1-Nov-2090", "31 Oct 2090 7:30"} {
		if !strings.Contains(v, want) {
			t.Errorf("list lacks %q:\n%s", want, v)
		}
	}
	if r := m.Snapshot().Rows[0]; r.Due != "1 Dec 2090" || r.Words[1].Text != "t:1-Nov-2090" {
		t.Errorf("row %+v", r)
	}
	today := todo.Midnight(time.Now())
	m = keyPress(typeText(keyPress(m, "a"), "Gym due:"), "right", "enter")
	want := "Gym " + today.AddDate(0, 0, 1).Format("due:2-Jan-2006 ")
	if m.input.Value() != want {
		t.Fatalf("due picker wrote %q, want %q", m.input.Value(), want)
	}
	m = typeText(m, "alarm:")
	m.pick.day = today.AddDate(0, 0, 9)
	m = keyPress(m, "enter")
	if s := today.AddDate(0, 0, 9).Format("alarm:2-Jan-2006T0700"); !strings.Contains(m.input.Value(), s) {
		t.Fatalf("alarm picker wrote %q, want %s", m.input.Value(), s)
	}
	// Tab reopens each picker on what was written.
	m = keyPress(m, "left", "tab")
	if m.pick == nil || !m.pick.day.Equal(today.AddDate(0, 0, 9)) || m.pick.min != 7*60 {
		t.Fatalf("alarm picker reopened on %+v", m.pick)
	}
	m = keyPress(m, "enter", "enter")
	if s := todoFile(t, m); !strings.Contains(s, "Gym due:"+day(today.AddDate(0, 0, 1))+" alarm:"+day(today.AddDate(0, 0, 9))+"T0700") {
		t.Fatalf("saved %q", s)
	}
}

func TestDateFormatSearch(t *testing.T) {
	m := datesModel(t, "DD/MM/YYYY", nil, "Rent due:2030-12-01", "Tax due:2031-01-12")
	m = keyPress(typeText(keyPress(m, "/"), "due:1/12/2030"), "enter")
	if got := shownTexts(m); len(got) != 1 || !strings.HasPrefix(got[0], "Rent") {
		t.Fatalf("search shows %q", got)
	}
	m.useDates(dates.Format{})
	if m.filter != "due:2030-12-01" {
		t.Errorf("filter after a format change %q", m.filter)
	}
	f, _ := dates.New("MM/DD/YYYY")
	m.useDates(f)
	m = keyPress(typeText(keyPress(m, "f", "s"), "rent"), "enter")
	c, _, _ := config.Load(m.cfg.Path)
	if m.statusErr || c.Filters["rent"] != "due:2030-12-01" {
		t.Errorf("saved %q (%s)", c.Filters["rent"], m.status)
	}
	if got := shownTexts(m); len(got) != 1 {
		t.Errorf("saved search shows %q", got)
	}
	m.calendar, m.calDay = true, time.Date(2031, 1, 12, 0, 0, 0, 0, time.Local)
	m.sideCursor = 0
	m.showDay(nil)
	if got := shownTexts(m); m.filter != "due:01/12/2031" || len(got) != 1 {
		t.Errorf("calendar day: filter %q shows %q", m.filter, got)
	}
}

func TestDateFormatScripts(t *testing.T) {
	m := datesModel(t, "MM/DD/YYYY", map[string]string{
		"due":  "return 'due:2030-12-01'",
		"swap": "kat.replace((kat.input:gsub('due:2030%-12%-01', 'due:2031-01-05')))",
	}, "x")
	m = keyPress(typeText(keyPress(m, "a"), "Rent /due"), "tab")
	if m.input.Value() != "Rent due:12/01/2030 " {
		t.Fatalf("script wrote %q", m.input.Value())
	}
	m = keyPress(typeText(m, "/swap"), "tab")
	if m.input.Value() != "Rent due:01/05/2031 " {
		t.Fatalf("script replaced with %q (%s)", m.input.Value(), m.status)
	}
}

func TestDatePicker(t *testing.T) {
	m := datesModel(t, "", nil, "Rent due:2090-12-01")
	saved := func() string {
		c, _, errs := config.Load(m.cfg.Path)
		if len(errs) > 0 {
			t.Fatal(errs)
		}
		return c.View.DateFormat
	}
	m = keyPress(typeText(keyPress(m, ":"), "date_format"), "enter")
	if m.mode != modeDates || m.pickIdx != 0 {
		t.Fatalf("mode %v row %d", m.mode, m.pickIdx)
	}
	m = keyPress(m, "j", "j")
	if m.cfg.View.DateFormat != "MM/DD/YYYY" || !strings.Contains(m.View(), "DATE FORMAT") {
		t.Fatalf("preview %q", m.cfg.View.DateFormat)
	}
	if m = keyPress(m, "esc"); !m.cfg.View.Dates.IsDefault() || saved() != "" || m.mode != modeNormal {
		t.Fatalf("esc left %q", m.cfg.View.DateFormat)
	}
	m.openDatePicker()
	if m = keyPress(m, "j", "j", "enter"); saved() != "MM/DD/YYYY" {
		t.Fatalf("saved %q: %s", saved(), m.status)
	}

	// custom…: a bad pattern can't be saved, and says why.
	m.openDatePicker()
	m = keyPress(m, "k", "k", "k", "enter")
	if m.mode != modeDatePattern || m.input.Value() != "MM/DD/YYYY" {
		t.Fatalf("custom: mode %v value %q", m.mode, m.input.Value())
	}
	m.input.SetValue("")
	m = keyPress(typeText(m, "YYYY-DD-MM"), "enter")
	if m.mode != modeDatePattern || !strings.Contains(m.Snapshot().Input.Hint, "can't be told apart") {
		t.Fatalf("bad pattern: mode %v hint %q", m.mode, m.inputHint())
	}
	m = keyPress(m, "esc")
	if m.cfg.View.DateFormat != "MM/DD/YYYY" || m.mode != modeNormal {
		t.Fatalf("esc left %q", m.cfg.View.DateFormat)
	}
	m.openDatePicker()
	m = keyPress(m, "k", "k", "k", "enter")
	m.input.SetValue("")
	m = keyPress(typeText(m, "YYYY/MM/DD"), "enter")
	if saved() != "YYYY/MM/DD" || m.mode != modeNormal {
		t.Fatalf("custom saved %q", saved())
	}
	// It has a row of its own from now on, and survives a reload.
	m = keyPress(m, "ctrl+r")
	m.openDatePicker()
	if rows := m.Snapshot().Dates; rows[m.pickIdx].Name != "YYYY/MM/DD" || len(rows) != 9 {
		t.Errorf("row %d of %+v", m.pickIdx, rows)
	}

	h := NewHeadless(m, HeadlessOptions{})
	h.Resize(100, 30)
	h.Pick(3, false)
	if s := h.Pick(3, true); s.Mode != "normal" || saved() != "DD/MM/YYYY" || s.Rows[0].Due != "01/12/2090" {
		t.Errorf("click: mode %s saved %q rows %+v", s.Mode, saved(), s.Rows)
	}
}

func TestHelpDatesStayAligned(t *testing.T) {
	m := datesModel(t, "D MMM YYYY", nil, "x")
	for i, l := range m.helpDates(tagsHelp) {
		if strings.Contains(tagsHelp[i], "2026-12-01") {
			if strings.Contains(l, "2026-12-01") || strings.Index(l, "rings")+strings.Index(l, "one alert") != strings.Index(tagsHelp[i], "rings")+strings.Index(tagsHelp[i], "one alert") {
				t.Errorf("%q", l)
			}
		}
	}
}

// Completing a task by typing x and a date keeps its creation date.
func TestDateFormatTypedCompletion(t *testing.T) {
	m := datesModel(t, "MM/DD/YYYY", nil, "2026-11-18 Foo")
	m, _ = update(m, tea.KeyMsg{Type: tea.KeyEnter})
	m.input.SetValue("x 12/31/2026 " + m.input.Value())
	m, _ = update(m, tea.KeyMsg{Type: tea.KeyEnter})
	if got, want := m.tasks[0].String(), "x 2026-12-31 2026-11-18 Foo"; got != want {
		t.Errorf("saved %q, want %q", got, want)
	}
}
