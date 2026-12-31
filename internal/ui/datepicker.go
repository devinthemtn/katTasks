package ui

import (
	"slices"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/devinthemtn/katTasks/internal/config"
	"github.com/devinthemtn/katTasks/internal/dates"
)

// Dates are shown, typed and searched in view.date_format, while tasks (and
// saved searches) keep YYYY-MM-DD. localize and canonical convert between
// the two.

func (m *Model) localize(s string) string  { return m.cfg.View.Dates.Localize(s, 0) }
func (m *Model) canonical(s string) string { return m.cfg.View.Dates.Canonical(s, 0) }

// dueTag is a due: word for day d, as it's typed.
func (m *Model) dueTag(d time.Time) string { return "due:" + m.cfg.View.Dates.Tag(d) }

// longDate is a date with its weekday: "Tue Dec 1, 2026".
func (m *Model) longDate(d time.Time) string {
	return d.Format("Mon ") + m.cfg.View.Dates.Show(d, "Jan 2, 2006")
}

// dateExample is a date as it can be typed after due:.
func (m *Model) dateExample() string {
	return m.cfg.View.Dates.Tag(time.Date(2026, 12, 1, 0, 0, 0, 0, time.Local))
}

// helpDates is help text with its example dates in the user's format, and
// the descriptions after them still lined up.
func (m *Model) helpDates(lines []string) []string {
	const iso = "2026-12-01"
	ex := m.dateExample()
	out := slices.Clone(lines)
	for i, l := range out {
		before, after, ok := strings.Cut(l, iso)
		if !ok || ex == iso {
			continue
		}
		word, desc, _ := strings.Cut(after, "  ")
		pad := len(after) - len(word) - len(strings.TrimLeft(desc, " "))
		out[i] = before + ex + word + strings.Repeat(" ", max(pad+len(iso)-len(ex), 1)) + strings.TrimLeft(desc, " ")
	}
	return out
}

// ---- the picker ----------------------------------------------------------------

// datePatterns are the picker's formats: the default (""), the presets and
// the one in use when the picker opened, if it's none of those.
func (m *Model) datePatterns() []string {
	ps := append([]string{""}, dates.Presets...)
	if p := m.datePrev.Pattern(); !slices.Contains(ps, p) {
		ps = append(ps, p)
	}
	return ps
}

// dateRows are the picker's rows: datePatterns, then one to type another.
func (m *Model) dateRows() []DateRow {
	now := time.Now()
	var rows []DateRow
	for _, p := range m.datePatterns() {
		f, _ := dates.New(p) // all valid
		r := DateRow{Name: p, Example: f.Show(now, "Jan 2")}
		if p == "" {
			r.Name, r.Example = "default", r.Example+", typed "+f.Tag(now)
		}
		rows = append(rows, r)
	}
	return append(rows, DateRow{Name: "custom…", Example: "type your own"})
}

func (m *Model) openDatePicker() {
	m.mode = modeDates
	m.datePrev, m.filterPrev = m.cfg.View.Dates, m.filter
	m.pickIdx = slices.Index(m.datePatterns(), m.datePrev.Pattern())
}

// useDates switches to a format, rewriting the current search in it.
func (m *Model) useDates(f dates.Format) {
	m.filter = f.Localize(m.canonical(m.filter), 0)
	m.cfg.View.Dates, m.cfg.View.DateFormat = f, f.Pattern()
}

// previewDates moves the picker to row i and shows dates in its format.
func (m *Model) previewDates(i int) {
	m.pickIdx = i
	f := m.datePrev // on "custom…"
	if ps := m.datePatterns(); i < len(ps) {
		f, _ = dates.New(ps[i])
	}
	m.useDates(f)
}

// cancelDates closes the picker, or its custom format input, and goes back
// to the format it opened with.
func (m *Model) cancelDates() {
	m.useDates(m.datePrev)
	m.filter = m.filterPrev
	m.mode = modeNormal
	m.input.Blur()
}

func (m *Model) updateDatePicker(msg tea.KeyMsg) {
	n := len(m.datePatterns()) + 1
	switch msg.String() {
	case "j", "down", "tab", "ctrl+n":
		m.previewDates((m.pickIdx + 1) % n)
	case "k", "up", "shift+tab", "ctrl+p":
		m.previewDates((m.pickIdx - 1 + n) % n)
	case "enter":
		if m.pickIdx == n-1 {
			m.mode = modeDatePattern
			m.startInput(m.datePrev.Pattern(), -1)
			return
		}
		m.saveDates()
	case "esc", "q":
		m.cancelDates()
	}
}

// saveDates records the format in use in config.toml.
func (m *Model) saveDates() {
	m.mode = modeNormal
	m.input.Blur()
	f := m.cfg.View.Dates
	name := f.Pattern()
	if name == "" {
		name = "default"
	}
	if err := config.Save(m.opts.ConfigPath, "view", "date_format", config.String(f.Pattern())); err != nil {
		m.setError("date format %s applied, but not saved: %v", name, err)
		return
	}
	m.setStatus("date format %s saved to %s", name, m.opts.ConfigPath)
}

// previewDatePattern shows dates in the format being typed, once it is one.
func (m *Model) previewDatePattern() {
	if f, err := dates.New(m.input.Value()); err == nil {
		m.useDates(f)
	}
}

// submitDatePattern saves the format typed. One that isn't valid stays in
// the input, whose hint says why.
func (m *Model) submitDatePattern() {
	f, err := dates.New(m.input.Value())
	if err != nil {
		return
	}
	m.useDates(f)
	m.saveDates()
}

func (m *Model) datePatternHint() string {
	v := strings.TrimSpace(m.input.Value())
	f, err := dates.New(v)
	switch {
	case v == "":
		return "YYYY YY MMMM MMM MM M DD D, with space - / . , between · empty is the default · esc cancel"
	case err != nil:
		return err.Error()
	}
	now := time.Now()
	return "today is " + f.Show(now, "") + ", typed due:" + f.Tag(now) + " · enter save · esc cancel"
}

func (m Model) viewDatePicker() string {
	lines := []string{m.st.header.Render("DATE FORMAT"), ""}
	for i, r := range m.dateRows() {
		name := padRight(r.Name, 14)
		marker, st := "  ", m.st.text
		if i == m.pickIdx {
			marker, st = m.st.prompt.Render("▌ "), m.st.prompt
		}
		lines = append(lines, marker+st.Render(name)+m.st.faint.Render("  "+r.Example))
	}
	lines = append(lines, "",
		m.st.faint.Render("j/k preview · enter save · esc cancel"),
		m.st.faint.Render("todo.txt itself always keeps YYYY-MM-DD"))
	return strings.Join(lines, "\n")
}
