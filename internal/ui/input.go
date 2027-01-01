// Text input (adding, editing, searching, naming) and autocomplete.

package ui

import (
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/devinthemtn/katTasks/internal/dates"
	"github.com/devinthemtn/katTasks/internal/todo"
)

func (m *Model) startAdd() {
	m.mode, m.editing = modeAdd, nil
	// Pre-fill the project/context selected in the sidebar.
	if e := m.currentEntry(); e.Kind == entryProject || e.Kind == entryContext {
		m.startInput(" "+e.Value, 0)
		return
	}
	m.startInput("", -1)
}

// popupWidth is the width inside the add/edit popup's border and padding.
func (m Model) popupWidth() int { return clamp(m.width-4, 20, 64) }

// fitInput sizes the input to the box it's drawn in (the add/edit popup,
// or the footer), so it scrolls its text to keep the cursor in view there.
func (m *Model) fitInput() {
	if m.mode == modeAdd || m.mode == modeEdit {
		m.input.Width = m.popupWidth() - 3 // "› " prompt plus the cursor cell
	} else {
		m.input.Width = m.width - 12
	}
	m.input.SetCursor(m.input.Position()) // rescroll for the new width
}

func (m *Model) startInput(val string, cursor int) {
	m.notePick, m.noteFor = nil, nil
	m.header = 0
	m.fitInput()
	m.input.SetValue(val)
	if cursor < 0 {
		m.input.CursorEnd()
	} else {
		m.input.SetCursor(cursor)
	}
	m.input.Focus()
	if m.mode == modeAdd || m.mode == modeEdit {
		m.loadScripts()
	}
	m.updateSuggestions()
}

func (m Model) updateInput(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	typingTask := m.mode == modeAdd || m.mode == modeEdit // not a search or a name
	switch msg.String() {
	case "esc":
		if m.mode == modeDatePattern {
			m.cancelDates()
			return m, nil
		}
		if m.mode == modeFilter {
			m.filter = ""
			m.refresh(nil)
		}
		m.mode = modeNormal
		m.input.Blur()
		return m, nil
	case "enter":
		if m.mode == modeDatePattern {
			m.submitDatePattern()
			return m, nil
		}
		// Like tab while the list is showing; a /script word still runs
		// and saves, below.
		if _, w := m.wordAtCursor(); typingTask && len(m.sugg) > 0 && !m.isScriptSuggestion() && m.sugg[m.suggIdx] != w && (m.suggIdx > 0 || !plainWord(w)) {
			cmd := m.acceptSuggestion()
			return m, cmd
		}
		if typingTask && !m.expandScripts() {
			if m.choice != nil {
				m.choice.submit = true // save once it's answered
			}
			return m, nil // the script's error is in the footer; keep typing
		}
		cmd := m.submitInput()
		return m, cmd
	case "tab":
		if len(m.sugg) > 0 {
			cmd := m.acceptSuggestion()
			return m, cmd
		}
		if typingTask && m.changeWord() {
			return m, nil
		}
	case "down", "ctrl+n":
		if m.moveSugg(1) {
			return m, nil
		}
	case "up", "ctrl+p", "shift+tab":
		if m.moveSugg(-1) {
			return m, nil
		}
	}
	before := m.input.Value()
	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	// A terminal sends fast typing as one message ("due:" or "e:"), so look
	// at the last rune typed, not the whole message. A paste doesn't count.
	typedColon := msg.Type == tea.KeyRunes && !msg.Paste && len(msg.Runes) > 0 && msg.Runes[len(msg.Runes)-1] == ':'
	if _, w := m.wordAtCursor(); typingTask && typedColon {
		switch {
		case strings.EqualFold(w, "alarm:"):
			m.openAlarmPicker()
			return m, cmd
		case strings.EqualFold(w, "due:"):
			m.openDuePicker()
			return m, cmd
		case isNoteWord(w):
			if list := m.openNotePicker(); list != nil {
				return m, tea.Batch(cmd, list)
			}
		}
	}
	if m.input.Value() != before {
		m.updateSuggestions()
	} else {
		// Only moving the cursor: hide the list, so the arrows (and enter)
		// don't get caught on every +project or due: word passed over.
		m.sugg, m.suggIdx = nil, 0
	}
	switch m.mode {
	case modeFilter:
		m.filter = m.input.Value()
		m.refresh(nil)
	case modeDatePattern:
		m.previewDatePattern()
	}
	return m, cmd
}

// savedStatus reports a task just added or saved, with a warning, shown as
// an error so it isn't missed, when an alert: or alarm: it was given (new,
// or changed from old) won't go off.
func (m *Model) savedStatus(msg string, old, t *todo.Task) {
	if w := m.timedWarning(old, t, time.Now()); w != "" {
		m.setError("%s, but %s", msg, w)
		return
	}
	m.setStatus("%s%s", msg, m.hiddenUntil(t))
}

// timedWarning says why t's alert: or alarm: won't go off, if it's new (or
// changed from old's) and it won't: turned off in the settings, or in the
// past. It also says when a due: typed in a date format isn't a date. "" when there's nothing to warn about.
func (m *Model) timedWarning(old, t *todo.Task, now time.Time) string {
	if f := m.cfg.View.Dates; !f.IsDefault() {
		v, ok := t.Tag("due")
		was := ""
		if old != nil {
			was, _ = old.Tag("due")
		}
		if _, isDate := t.Due(); ok && !isDate && v != was {
			return fmt.Sprintf("due:%s isn't a date (%s)", v, f.Name())
		}
	}
	changed := func(get func(*todo.Task) (time.Time, bool)) (time.Time, bool) {
		at, ok := get(t)
		if !ok || t.Done {
			return at, false
		}
		if old != nil {
			if was, had := get(old); had && was.Equal(at) {
				return at, false
			}
		}
		return at, true
	}
	if at, ok := changed((*todo.Task).AlertTime); ok {
		a := m.cfg.Alerts
		switch {
		case !a.Enabled:
			return "alerts are off in the settings ([alerts] enabled), so its alert: won't go off"
		case !a.Popup && !a.Sound:
			return "[alerts] popup and sound are both off, so its alert: won't show"
		case at.Before(now.Add(-time.Minute)):
			return "its alert: is in the past, so it won't go off"
		}
	}
	if at, ok := changed((*todo.Task).Alarm); ok {
		switch {
		case !m.cfg.Alarms.Enabled:
			return "alarms are off in the settings ([alarms] enabled), so its alarm: won't ring"
		case at.Before(now.Add(-time.Minute)):
			return "its alarm: is in the past, so it won't ring"
		}
	}
	return ""
}

// moveSugg moves the highlight d places through the suggestions, wrapping
// around; false if there are none.
func (m *Model) moveSugg(d int) bool {
	if len(m.sugg) == 0 {
		return false
	}
	m.suggIdx = (m.suggIdx + d + len(m.sugg)) % len(m.sugg)
	return true
}

func (m *Model) submitInput() tea.Cmd {
	val := strings.TrimSpace(m.input.Value())
	md := m.mode
	m.mode = modeNormal
	m.input.Blur()
	m.sugg = nil
	var cmd tea.Cmd

	switch md {
	case modeSaveName:
		m.saveFilter(val)
	case modeFilter:
		m.filter = val
		m.refresh(nil)
	case modeAdd:
		if val == "" {
			m.setStatus("nothing added")
			return nil
		}
		t := todo.NewTask(m.canonical(val), time.Now(), m.cfg.Tasks.AddCreationDate)
		if m.mutate(func() { m.tasks = append(m.tasks, t) }) {
			m.savedStatus("added", nil, t)
			cmd = m.linkSaved(t)
		}
		m.refresh(t)
	case modeEdit:
		t := m.editing
		m.editing = nil
		if t == nil {
			return nil
		}
		if val == "" {
			m.setStatus("edit cancelled (empty) — use d to delete")
			return nil
		}
		header := m.header
		if header > 0 && !t.Done && strings.HasPrefix(val, "x ") {
			header++ // completed by typing x and a date, before the creation date
		}
		nt := todo.Parse(m.cfg.View.Dates.Canonical(val, header))
		nt.Normalize(time.Now())
		if nt.String() == t.String() {
			m.status = ""
			return m.linkSaved(t)
		}
		old := t.Clone()
		if m.mutate(func() { *t = *nt }) {
			m.savedStatus("saved", old, t)
			cmd = m.linkSaved(t)
		}
		m.refresh(t)
	}
	return cmd
}

var keywordWords = []string{
	"due:", "due:today", "due:tomorrow", "due:mon", "due:tue", "due:wed", "due:thu", "due:fri", "due:sat", "due:sun", "due:+1w", "due:+1m",
	"alarm:", "alert:", "note:",
	"rep:1d", "rep:1b", "rep:1w", "rep:2w", "rep:1m", "rep:1y", "rep:+1w", "rep:+1m", "rep:+1y",
}

// plainWord reports whether w could be just a word that happens to start a
// tag's name ("the sales rep", "rent is due"). Enter saves after one of those
// unless another suggestion was chosen; tab still completes it.
func plainWord(w string) bool {
	return w != "" && !strings.ContainsAny(w[:1], "+@/") && !strings.Contains(w, ":")
}

// isRecurWord reports whether w is a rep: word, or a rec: one, the older name
// for the same tag.
func isRecurWord(w string) bool {
	lw := strings.ToLower(w)
	return strings.HasPrefix(lw, "rep:") || strings.HasPrefix(lw, "rec:")
}

// recurSuggestions are the rep: words of keywordWords, written with rec:
// if that is how word (lowercase) starts.
func recurSuggestions(word string) []string {
	var out []string
	for _, k := range keywordWords {
		if v, ok := strings.CutPrefix(k, "rep:"); ok {
			if strings.HasPrefix(word, "rec") {
				k = "rec:" + v
			}
			out = append(out, k)
		}
	}
	return out
}

// alertLengths are the alert: lengths suggested after "alert:": eight, as
// many as the list shows. Any other length can be typed.
var alertLengths = []string{"5m", "10m", "15m", "20m", "30m", "45m", "1h", "2h"}

// alertSuggestions are alert: words for word (lowercase, starting
// "alert:"): what's been typed first, when it reads as a length of time
// (alert:3h5m), then the common lengths that start with it.
func alertSuggestions(word string) []string {
	v := strings.TrimPrefix(word, "alert:")
	var out []string
	if _, ok := todo.ParseIn(v); ok {
		out = append(out, word)
	}
	bare := strings.TrimPrefix(v, "+") // alert:+5m doesn't list alert:5m too
	for _, l := range alertLengths {
		if l != bare && strings.HasPrefix(l, bare) {
			out = append(out, "alert:"+l)
		}
	}
	return out
}

// isAlertWord reports whether w is an alert: word.
func isAlertWord(w string) bool { return strings.HasPrefix(strings.ToLower(w), "alert:") }

// alertDesc explains an alert: suggestion, always a length of time: when
// it goes off. Past today it gives the day too.
func alertDesc(s string, now time.Time, f dates.Format) string {
	d, ok := todo.ParseIn(s[len("alert:"):])
	if !ok {
		return ""
	}
	at := now.Add(d).Round(time.Minute)
	when := todo.ClockOf(at)
	if todo.Midnight(at) != todo.Midnight(now) {
		when = at.Format("Mon ") + f.Show(at, "Jan 2") + " " + when
	}
	return "alert at " + when + ", " + untilText(now.Add(d), now)
}

// suggDesc is the note shown after the suggestions for the highlighted
// one: a /script's description, or when an alert: goes off.
func (m *Model) suggDesc() string {
	if m.suggIdx >= len(m.sugg) {
		return ""
	}
	s := m.sugg[m.suggIdx]
	switch {
	case m.isScriptSuggestion():
		return m.scriptDesc(s)
	case isAlertWord(s):
		return alertDesc(s, time.Now(), m.cfg.View.Dates)
	}
	return ""
}

// atSuggestions are at: times for word (lowercase, starting "at:"), soonest
// after now first. "at:" alone gives the next half hours; a partial time
// ("at:9", "at:143") gives the quarter hours it could be, and one with a or
// p in it ("at:3p") gives 12-hour times. They're written without a colon
// (at:930, at:1430, at:315pm), as todo.txt wants tag values.
func atSuggestions(word string, now time.Time) []string {
	v := strings.TrimPrefix(word, "at:")
	step := 15
	if v == "" {
		step = 30
	}
	twelve := strings.ContainsAny(v, "ap")
	start := now.Hour()*60 + now.Minute()
	start += step - start%step // the next slot after now
	var out []string
	for i := 0; i < 24*60/step; i++ {
		min := (start + i*step) % (24 * 60)
		if !twelve {
			out = append(out, "at:"+todo.FormatClockTag(min))
			continue
		}
		h, mm, ap := min/60, min%60, "am"
		if h >= 12 {
			ap = "pm"
		}
		if h = h % 12; h == 0 {
			h = 12
		}
		if mm == 0 {
			out = append(out, fmt.Sprintf("at:%d%s", h, ap))
		} else {
			out = append(out, fmt.Sprintf("at:%d%02d%s", h, mm, ap))
		}
	}
	return out
}

// wordAtCursor returns the start index (in runes) and text of the word that
// ends at the cursor.
func (m *Model) wordAtCursor() (int, string) {
	val := []rune(m.input.Value())
	pos := clamp(m.input.Position(), 0, len(val))
	start := pos
	for start > 0 && val[start-1] != ' ' {
		start--
	}
	return start, string(val[start:pos])
}

// wordSpanAtCursor returns where (in runes) the whole word the cursor is
// in, or just after, starts and ends.
func (m *Model) wordSpanAtCursor() (int, int) {
	val := []rune(m.input.Value())
	pos := clamp(m.input.Position(), 0, len(val))
	start, end := pos, pos
	for start > 0 && val[start-1] != ' ' {
		start--
	}
	for end < len(val) && val[end] != ' ' {
		end++
	}
	return start, end
}

// wordKind is "project", "context" or "tag" for a word that has a list or
// a picker to change it with (+project, @context, due:, alarm:, rep:, at:),
// and "" for any other word.
func wordKind(w string) string {
	lw := strings.ToLower(w)
	switch {
	case len(w) > 1 && w[0] == '+':
		return "project"
	case len(w) > 1 && w[0] == '@':
		return "context"
	case isDueWord(w), isAlarmWord(w), isAlertWord(w), isRecurWord(w), strings.HasPrefix(lw, "at:"):
		return "tag"
	}
	return ""
}

// inputWord is a word of the line being typed that wordKind knows, from
// rune start to end.
type inputWord struct {
	start, end int
	kind       string
}

// inputWords finds the words of val that can be changed with tab.
func inputWords(val string) []inputWord {
	var out []inputWord
	r := []rune(val)
	for i := 0; i < len(r); {
		if r[i] == ' ' {
			i++
			continue
		}
		j := i
		for j < len(r) && r[j] != ' ' {
			j++
		}
		if k := wordKind(string(r[i:j])); k != "" {
			out = append(out, inputWord{i, j, k})
		}
		i = j
	}
	return out
}

// changeWord handles tab on a word wordKind knows: it puts the cursor at
// the word's end and opens its picker (due:, alarm:) or lists the other
// values it could be (other projects or contexts, rep: intervals, at:
// times), to replace the whole word with. False if the cursor isn't on one.
func (m *Model) changeWord() bool {
	start, end := m.wordSpanAtCursor()
	w := string([]rune(m.input.Value())[start:end])
	if wordKind(w) == "" {
		return false
	}
	m.input.SetCursor(end)
	lw := strings.ToLower(w)
	var pool []string
	switch {
	case isDueWord(w):
		m.openDuePicker()
		return true
	case isAlarmWord(w):
		m.openAlarmPicker()
		return true
	case w[0] == '+' || w[0] == '@':
		for _, k := range m.known {
			if k[0] == w[0] {
				pool = append(pool, k)
			}
		}
	case isAlertWord(w):
		pool = alertSuggestions("alert:")
	case isRecurWord(w):
		pool = recurSuggestions(lw)
	default: // at:
		pool = atSuggestions("at:", time.Now())
	}
	m.sugg, m.suggIdx = nil, 0
	for _, c := range pool {
		if !strings.EqualFold(c, w) {
			m.sugg = append(m.sugg, c)
			if len(m.sugg) == 8 {
				break
			}
		}
	}
	return true
}

func (m *Model) updateSuggestions() {
	prev := ""
	if m.suggIdx < len(m.sugg) {
		prev = m.sugg[m.suggIdx]
	}
	m.sugg, m.suggIdx = nil, 0
	_, w := m.wordAtCursor()
	if w == "" {
		return
	}
	lw := strings.ToLower(w)
	var pool []string
	switch {
	case w[0] == '/' && (m.mode == modeAdd || m.mode == modeEdit):
		m.sugg = m.scriptSuggestions(w)
		m.keepSugg(prev)
		return
	case w[0] == '+' || w[0] == '@':
		pool = m.known
	case strings.HasPrefix(lw, "at:"):
		if m.mode == modeFilter {
			return
		}
		pool = atSuggestions(lw, time.Now())
		lw = strings.ReplaceAll(lw, ":", "")
		lw = "at:" + lw[len("at"):] // "at:14:3" matches at:1430
	case isAlertWord(w):
		if m.mode == modeFilter {
			return
		}
		m.sugg = alertSuggestions(lw)
		m.sugg = m.sugg[:min(len(m.sugg), 8)]
		m.keepSugg(prev)
		return
	case len(lw) >= 3 && (strings.HasPrefix("due:", lw) || strings.HasPrefix(lw, "due:") ||
		strings.HasPrefix("rep:", lw) || strings.HasPrefix("rec:", lw) || isRecurWord(w) ||
		strings.HasPrefix("note:", lw) ||
		strings.HasPrefix("alarm:", lw) && !strings.HasPrefix(lw, "alarm:") ||
		strings.HasPrefix("alert:", lw) && !strings.HasPrefix(lw, "alert:")):
		if m.mode == modeFilter {
			return
		}
		pool = keywordWords
		if strings.HasPrefix(lw, "rec") {
			pool = recurSuggestions(lw)
		}
	default:
		return
	}
	for _, c := range pool {
		if c != w && strings.HasPrefix(strings.ToLower(c), lw) {
			m.sugg = append(m.sugg, c)
			if len(m.sugg) == 8 {
				break
			}
		}
	}
	m.keepSugg(prev)
}

// keepSugg keeps prev highlighted if the new suggestions still have it.
func (m *Model) keepSugg(prev string) {
	for i, s := range m.sugg {
		if s == prev {
			m.suggIdx = i
		}
	}
}

func (m *Model) acceptSuggestion() tea.Cmd {
	start, w := m.wordAtCursor()
	s := m.sugg[m.suggIdx]
	val := []rune(m.input.Value())
	end := start + len([]rune(w))
	if m.isScriptSuggestion() {
		if sc, ok := m.findScript(s[1:]); ok {
			m.runInlineScript(sc, start, end)
		}
		m.updateSuggestions()
		return nil
	}
	if s == "alarm:" || s == "due:" || s == "note:" { // completing to these opens a picker
		m.input.SetValue(string(val[:start]) + s + string(val[end:]))
		m.input.SetCursor(start + len([]rune(s)))
		switch s {
		case "due:":
			m.openDuePicker()
		case "note:":
			cmd := m.openNotePicker()
			if cmd == nil {
				m.updateSuggestions()
			}
			return cmd
		default:
			m.openAlarmPicker()
		}
		return nil
	}
	rest := val[end:]
	ins := []rune(s)
	if s == "alert:" { // stay on the word, for its list of lengths
		m.input.SetValue(string(val[:start]) + s + string(rest))
		m.input.SetCursor(start + len(ins))
		m.updateSuggestions()
		return nil
	}
	if len(rest) == 0 || rest[0] != ' ' {
		ins = append(ins, ' ')
	}
	nv := string(val[:start]) + string(ins) + string(rest)
	m.input.SetValue(nv)
	m.input.SetCursor(start + len(ins))
	m.updateSuggestions()
	if m.mode == modeFilter {
		m.filter = m.input.Value()
		m.refresh(nil)
	}
	return nil
}
