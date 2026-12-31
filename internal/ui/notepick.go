package ui

import (
	"sort"
	"strconv"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/devinthemtn/katTasks/internal/listview"
	"github.com/devinthemtn/katTasks/internal/todo"
)

// Typing "note:" while adding or editing a task opens this list over the
// popup, to choose the katnotes note the task goes in, or type the title of
// a new one. The choice is kept beside the line, not in it, and nothing is
// done with it until the task is saved (linkSaved), so cancelling the popup
// leaves no stray note behind.

// noteChoice is the note a task will be linked to when it's saved: the
// existing one key names ("page/house", "today"), or a new page.
type noteChoice struct {
	key   string
	title string
	isNew bool
}

func (c *noteChoice) String() string {
	if c.isNew {
		return "new note: " + c.title
	}
	return "note: " + c.title
}

// notePickRow is a row of the list. A nil choice is "No note".
type notePickRow struct {
	name, desc string
	choice     *noteChoice
}

type notePick struct {
	start, end int // the note: word, in runes of the input
	query      string
	notes      []katnotesNote
	loading    bool
	err        error
	rows       []notePickRow
	idx        int
}

// notePickListedMsg is the note list for the picker p.
type notePickListedMsg struct {
	p     *notePick
	notes []katnotesNote
	err   error
}

const notePickRows = 7 // rows the terminal shows at once

func isNoteWord(w string) bool { return strings.EqualFold(w, "note:") }

// noteBlocked says why the task being typed can't be linked to a note, or "".
func (m *Model) noteBlocked() string {
	return cantLink(todo.Parse(strings.TrimSpace(m.input.Value())))
}

func cantLink(t *todo.Task) string {
	if note, ok := listview.LinkedNote(t); ok {
		return "already linked to " + orUnknown(note)
	}
	if t.Done {
		return "a completed task can't be linked to a note"
	}
	return ""
}

// openNotePicker opens the list on the note: word that ends at the cursor
// and fetches the notes. It does nothing for a task that can't be linked;
// noteLine says why.
func (m *Model) openNotePicker() tea.Cmd {
	if m.noteBlocked() != "" {
		return nil
	}
	start, w := m.wordAtCursor()
	p := &notePick{start: start, end: start + len([]rune(w)), loading: true}
	m.notePick, m.sugg = p, nil
	prog := m.cfg.Katnotes.Command
	return func() tea.Msg {
		ns, err := listNotes(prog)
		return notePickListedMsg{p, ns, err}
	}
}

func (m *Model) notePickListed(msg notePickListedMsg) {
	if m.notePick != msg.p {
		return // closed meanwhile
	}
	p := m.notePick
	p.loading, p.notes, p.err = false, msg.notes, msg.err
	m.filterNotes()
}

// filterNotes lists the rows for what's been typed: the notes it's found in,
// best match first, then a new note with that title, unless a page has it.
func (m *Model) filterNotes() {
	p := m.notePick
	p.rows, p.idx = nil, 0
	if p.loading || p.err != nil {
		return
	}
	title := strings.Join(strings.Fields(p.query), " ")
	q := strings.ToLower(title)
	type scored struct {
		row   notePickRow
		score int
	}
	var hits []scored
	add := func(name, key string) {
		s := max(fuzzyScore(q, name), fuzzyScore(q, key)-1)
		// Letters scattered over a title aren't a match here: enter would
		// pick that note when a new one was meant.
		if q == "" || s > 1000 {
			hits = append(hits, scored{notePickRow{name, key, &noteChoice{key: key, title: name}}, s})
		}
	}
	add("Today's journal", "today")
	exists := false
	for _, n := range p.notes {
		name := n.Title
		if name == "" {
			name = n.ID
		}
		exists = exists || n.Kind == "page" && strings.EqualFold(name, title)
		add(name, n.Kind+"/"+n.ID)
	}
	sort.SliceStable(hits, func(a, b int) bool { return hits[a].score > hits[b].score })
	for _, h := range hits {
		p.rows = append(p.rows, h.row)
	}
	if title != "" && !exists {
		p.rows = append(p.rows, notePickRow{"Create \"" + title + "\"", "new note", &noteChoice{title: title, isNew: true}})
	}
	if title == "" && m.noteFor != nil {
		p.rows = append([]notePickRow{{name: "No note", desc: "don't link this task"}}, p.rows...)
		p.idx = 1
	}
}

// notePickKey handles a key while the list is open. It reports false for a
// key to type into the line instead: a space right after "note:", which is
// then just a word of the task.
func (m *Model) notePickKey(msg tea.KeyMsg) bool {
	p := m.notePick
	switch msg.String() {
	case "esc":
		m.closeNotePicker()
	case "enter", "tab":
		m.pickNote(p.idx)
	case "down", "ctrl+n":
		if n := len(p.rows); n > 0 {
			p.idx = (p.idx + 1) % n
		}
	case "up", "ctrl+p", "shift+tab":
		if n := len(p.rows); n > 0 {
			p.idx = (p.idx - 1 + n) % n
		}
	case "backspace":
		if r := []rune(p.query); len(r) > 0 {
			p.query = string(r[:len(r)-1])
			m.filterNotes()
		} else {
			m.closeNotePicker()
		}
	case "ctrl+u":
		p.query = ""
		m.filterNotes()
	default:
		if msg.Alt || msg.Type != tea.KeyRunes && msg.Type != tea.KeySpace {
			return true
		}
		if msg.String() == " " && p.query == "" {
			m.notePick = nil
			return false
		}
		p.query += string(msg.Runes)
		m.filterNotes()
	}
	return true
}

// pickNote chooses row i and closes the list.
func (m *Model) pickNote(i int) {
	if i < 0 || i >= len(m.notePick.rows) {
		return // still listing, or katnotes failed
	}
	m.noteFor = m.notePick.rows[i].choice
	m.closeNotePicker()
}

// closeNotePicker closes the list and takes the note: word, and one of the
// spaces around it, out of the line.
func (m *Model) closeNotePicker() {
	p := m.notePick
	m.notePick = nil
	val := []rune(m.input.Value())
	end := min(p.end, len(val))
	start := min(p.start, end)
	if end < len(val) && val[end] == ' ' && (start == 0 || val[start-1] == ' ') {
		end++
	}
	m.input.SetValue(string(val[:start]) + string(val[end:]))
	m.input.SetCursor(start)
	m.updateSuggestions()
}

// noteLine is the popup's line about the task's note: the one chosen, or
// why "note:" didn't open the list. "" for none.
func (m *Model) noteLine() string {
	if _, w := m.wordAtCursor(); isNoteWord(w) && m.notePick == nil {
		if why := m.noteBlocked(); why != "" {
			return why
		}
	}
	if m.noteFor != nil {
		return m.noteFor.String()
	}
	return ""
}

// message is what to show in place of the rows, if there are none.
func (p *notePick) message() string {
	switch {
	case p.loading:
		return "listing notes…"
	case p.err != nil:
		return p.err.Error()
	}
	return ""
}

// viewNotePicker draws the list for the task popup, w cells wide.
func (m Model) viewNotePicker(w int) []string {
	p := m.notePick
	cut := func(s string) string { return ansi.Truncate(s, w, "…") }
	query := m.st.text.Render(p.query) + m.st.text.Reverse(true).Render(" ")
	if p.query == "" {
		query += m.st.faint.Render(" type to search, or a new note's title")
	}
	lines := []string{cut(m.st.prompt.Render("note › ") + query), ""}
	if msg := p.message(); msg != "" {
		st := m.st.faint
		if p.err != nil {
			st = m.st.err
		}
		lines = append(lines, strings.Split(ansi.Wrap(st.Render(msg), w, ""), "\n")...)
	}
	start := max(p.idx-notePickRows+1, 0)
	for i := start; i < len(p.rows) && i < start+notePickRows; i++ {
		r := p.rows[i]
		name := " " + ansi.Truncate(r.name, max(w*2/3, 1), "…") + " "
		if i == p.idx {
			name = m.st.suggestOn.Padding(0).Render(name)
		} else {
			name = m.st.text.Render(name)
		}
		lines = append(lines, cut(name+m.st.faint.Render(" "+r.desc)))
	}
	if more := len(p.rows) - start - notePickRows; more > 0 {
		lines = append(lines, m.st.faint.Render(" "+strconv.Itoa(more)+" more"))
	}
	key := func(k string) string { return m.st.helpKey.Render(k) }
	return append(lines, "", cut(key("↑↓")+m.st.faint.Render(" choose · ")+
		key("enter")+m.st.faint.Render(" pick · ")+key("esc")+m.st.faint.Render(" cancel")))
}
