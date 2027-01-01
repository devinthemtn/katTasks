// Linking tasks to katnotes notes (github.com/devinthemtn/katnotes).
//
// katnotes does the linking: "katnotes tasks import" tags the todo.txt line
// with kn:<id> note:<kind/id> and adds the task to the note. katTasks only
// picks the note (add_to_note, or note: while typing a task: see
// notepick.go), runs it, and reloads todo.txt; open_note runs katnotes
// (or katnotes-gui) with --open <kind/id>.

package ui

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os/exec"
	"path/filepath"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/devinthemtn/katTasks/internal/listview"
	"github.com/devinthemtn/katTasks/internal/todo"
)

// katnotesNote is one entry of "katnotes --json ls".
type katnotesNote struct {
	Kind  string `json:"kind"`
	ID    string `json:"id"`
	Title string `json:"title"`
}

// notesListedMsg is the note list for the add_to_note picker.
type notesListedMsg struct {
	raw   string // the task's todo.txt line
	notes []katnotesNote
	err   error
}

// noteLinkedMsg is the result of "katnotes tasks import".
type noteLinkedMsg struct {
	key, raw, out string
	warn          string // about the task itself, from saving it
	err           error
}

// noteOpenedMsg is sent when the katnotes TUI that open_note ran exits.
type noteOpenedMsg struct {
	key string
	err error
}

// katnotesErr explains a failure to run prog: a missing program names the
// setting to change; otherwise the program's own message.
func katnotesErr(prog, setting string, out []byte, err error) error {
	if errors.Is(err, exec.ErrNotFound) || errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("%s not found: set [katnotes] %s in the settings", prog, setting)
	}
	if msg := lastLine(strings.TrimSpace(string(out))); msg != "" {
		// katnotes already says "katnotes: …"; don't say it twice.
		msg = strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(msg, filepath.Base(prog)+":"), "Error:"))
		return fmt.Errorf("%s: %s", filepath.Base(prog), msg)
	}
	return fmt.Errorf("%s: %v", prog, err)
}

func lastLine(s string) string {
	if i := strings.LastIndexByte(s, '\n'); i >= 0 {
		return strings.TrimSpace(s[i+1:])
	}
	return s
}

// addToNote starts add_to_note for the task under the cursor: it lists the
// notes in the background, then opens the picker (notesListed).
func (m *Model) addToNote() tea.Cmd {
	t := m.selected()
	if t == nil {
		return nil
	}
	if note, ok := listview.LinkedNote(t); ok {
		m.setStatus("already linked to %s (%s opens it)", orUnknown(note), m.openNoteKey())
		return nil
	}
	if m.stale() {
		m.setError("todo.txt changed on disk — press r to reload first")
		return nil
	}
	prog, raw := m.cfg.Katnotes.Command, t.String()
	m.setStatus("listing katnotes notes…")
	return func() tea.Msg {
		ns, err := listNotes(prog)
		return notesListedMsg{raw: raw, notes: ns, err: err}
	}
}

// runKatnotes runs "prog --json args..." and decodes what it prints into v.
func runKatnotes(prog string, v any, args ...string) error {
	out, err := exec.Command(prog, append([]string{"--json"}, args...)...).Output()
	if err != nil {
		var stderr []byte
		if ee, ok := err.(*exec.ExitError); ok {
			stderr = ee.Stderr
		}
		return katnotesErr(prog, "command", stderr, err)
	}
	if err := json.Unmarshal(out, v); err != nil {
		return fmt.Errorf("%s --json %s: %v", prog, args[0], err)
	}
	return nil
}

func listNotes(prog string) (ns []katnotesNote, err error) {
	err = runKatnotes(prog, &ns, "ls")
	return ns, err
}

// createNote makes a page with this title and returns its key (kind/id).
func createNote(prog, title string) (string, error) {
	var n katnotesNote
	if err := runKatnotes(prog, &n, "new", "--no-edit", "--", title); err != nil {
		return "", err
	}
	if n.Kind == "" || n.ID == "" {
		return "", fmt.Errorf("%s new didn't say which note it created", prog)
	}
	return n.Kind + "/" + n.ID, nil
}

// notesListed opens the command palette as a note picker: typing filters
// the notes, enter links the task to the chosen one.
func (m *Model) notesListed(msg notesListedMsg) {
	if msg.err != nil {
		m.setError("%v", msg.err)
		return
	}
	pick := func(key string) func(m *Model) tea.Cmd {
		return func(m *Model) tea.Cmd { return m.linkToNote(msg.raw, key) }
	}
	items := []paletteItem{{name: "Today's journal", desc: "journal/today", run: pick("today")}}
	for _, n := range msg.notes {
		key := n.Kind + "/" + n.ID
		title := n.Title
		if title == "" {
			title = n.ID
		}
		items = append(items, paletteItem{name: title, desc: key, run: pick(key)})
	}
	m.status = ""
	m.mode = modePalette
	m.palPrompt, m.palEmpty = "add to note › ", "no matching note"
	m.palItems, m.palIdx = items, 0
	m.input.SetValue("")
	m.input.Focus()
	m.filterPalette()
}

// linkToNote runs "katnotes tasks import" for the task line raw.
func (m *Model) linkToNote(raw, key string) tea.Cmd {
	if m.stale() {
		m.setError("todo.txt changed on disk — press r to reload first")
		return nil
	}
	prog, file := m.cfg.Katnotes.Command, m.cfg.Files.Todo
	m.setStatus("linking to %s…", key)
	m.linking++
	return func() tea.Msg { return importTask(prog, file, key, raw) }
}

// importTask has katnotes add the todo.txt line raw to the note key.
func importTask(prog, file, key, raw string) noteLinkedMsg {
	out, err := exec.Command(prog, "tasks", "import", "--file", file, "--to", key, "--", raw).CombinedOutput()
	if err != nil {
		return noteLinkedMsg{key: key, raw: raw, err: katnotesErr(prog, "command", out, err)}
	}
	return noteLinkedMsg{key: key, raw: raw, out: string(out)}
}

// linkSaved links t, just added or saved, to the note chosen for it with
// note:, creating the note first if it's a new one.
func (m *Model) linkSaved(t *todo.Task) tea.Cmd {
	c := m.noteFor
	m.noteFor = nil
	if c == nil {
		return nil
	}
	if why := cantLink(t); why != "" {
		m.setError("saved, but not linked: %s", why)
		return nil
	}
	if m.stale() {
		m.setError("not linked: todo.txt changed on disk — press r to reload, then use add_to_note")
		return nil
	}
	warn := ""
	if m.statusErr && m.status != "" { // savedStatus's warning; keep it for noteLinked to repeat
		warn = m.status
	} else {
		m.setStatus("saved; linking to %s…", c)
	}
	prog, file, raw, key := m.cfg.Katnotes.Command, m.cfg.Files.Todo, t.String(), c.key
	m.linking++
	return func() tea.Msg {
		if !c.isNew {
			msg := importTask(prog, file, key, raw)
			msg.warn = warn
			if msg.err != nil {
				msg.err = fmt.Errorf("task saved, but not linked: %w", msg.err)
			}
			return msg
		}
		key, err := createNote(prog, c.title)
		if err != nil {
			return noteLinkedMsg{raw: raw, err: fmt.Errorf("task saved, but the note wasn't created: %w", err)}
		}
		msg := importTask(prog, file, key, raw)
		msg.warn = warn
		if msg.err != nil {
			msg.err = fmt.Errorf("task saved and %s created, but not linked: %w", key, msg.err)
		}
		return msg
	}
}

// quit quits, once katnotes is done linking: leaving halfway could create a
// note without its task. Asked again, it doesn't wait.
func (m *Model) quit() tea.Cmd {
	if m.linking == 0 || m.quitAsked {
		return tea.Quit
	}
	m.quitting = true
	again := "quit again"
	if ks := m.km.keysFor("quit"); len(ks) > 0 {
		again = "press " + ks[0] + " again"
	}
	m.setStatus("finishing the note link; %s to quit now", again)
	return nil
}

// noteLinked reloads todo.txt after katnotes tagged the line, keeping the
// cursor where it is, and an edit begun in the meantime.
func (m *Model) noteLinked(msg noteLinkedMsg) {
	m.linking = max(m.linking-1, 0)
	if msg.err != nil {
		m.quitting = false
		m.setError("%v", msg.err)
		return
	}
	keep, editing := "", ""
	if t := m.selected(); t != nil {
		keep = t.String()
	}
	if m.mode == modeEdit && m.editing != nil {
		editing = m.editing.String()
	}
	before := map[string]int{} // how many tasks have each line
	for _, t := range m.tasks {
		before[t.String()]++
	}
	if err := m.load(); err != nil {
		m.quitting = false
		m.setError("linked, but reloading todo.txt failed: %v", err)
		return
	}
	if m.mode == modeConfirm {
		m.mode = modeNormal // the question was about tasks load has replaced
	}
	m.undo = nil // the file changed outside the undo history
	// The linked task is the line that's new. If none is (todo.txt was
	// reloaded meanwhile), it's the first linked one with that text.
	var linked *todo.Task
	for _, t := range m.tasks {
		line := t.String()
		old := before[line] > 0
		if old {
			before[line]--
		}
		if _, ok := listview.LinkedNote(t); !ok || !strings.HasPrefix(line, msg.raw) {
			continue
		}
		if !old {
			linked = t
			break
		}
		if linked == nil {
			linked = t
		}
	}
	// find is the reloaded task that was the line old.
	find := func(old string) *todo.Task {
		if old == msg.raw && linked != nil {
			return linked
		}
		for _, t := range m.tasks {
			if t.String() == old {
				return t
			}
		}
		return nil
	}
	if t := find(keep); keep != "" && t != nil {
		m.refresh(t)
	}
	if editing != "" {
		m.editing = find(editing)
		switch {
		case m.editing == nil:
			m.mode = modeAdd // the line is gone; don't lose what was typed
		case m.editing == linked:
			// Saving the edit without the new tags would undo the link.
			pos := m.input.Position()
			m.input.SetValue(strings.TrimRight(m.input.Value(), " ") + strings.TrimPrefix(linked.String(), msg.raw))
			m.input.SetCursor(pos)
		}
	}
	where := msg.key
	if linked != nil {
		if note, _ := listview.LinkedNote(linked); note != "" {
			where = note
		}
	}
	if strings.Contains(msg.out, "warning") {
		m.setStatus("linked to %s — %s", where, lastLine(strings.TrimSpace(msg.out)))
		return
	}
	if msg.warn != "" {
		m.setError("%s · linked to %s", msg.warn, where)
		return
	}
	m.setStatus("linked to %s · %s opens it", where, m.openNoteKey())
}

// openNoteKey is how to run open_note: its key, or its command.
func (m *Model) openNoteKey() string {
	if ks := m.km.keysFor("open_note"); len(ks) > 0 {
		return ks[0]
	}
	return ":open_note"
}

// openNote opens the note the task under the cursor is linked to: the
// katnotes TUI in place of katTasks in a terminal, katnotes-gui from
// katTasks-gui.
func (m *Model) openNote() tea.Cmd {
	t := m.selected()
	if t == nil {
		return nil
	}
	key, ok := listview.LinkedNote(t)
	if !ok || key == "" {
		m.setError("this task isn't linked to a note (add_to_note links it)")
		return nil
	}
	if m.windowed {
		prog := m.cfg.Katnotes.GUICommand
		c := exec.Command(prog, "--open", key)
		if err := c.Start(); err != nil {
			m.setError("%v", katnotesErr(prog, "gui_command", nil, err))
			return nil
		}
		go c.Wait() //nolint:errcheck // it runs on its own; a second launch hands over and exits
		m.setStatus("opened %s in %s", key, prog)
		return nil
	}
	prog := m.cfg.Katnotes.Command
	if _, err := exec.LookPath(prog); err != nil {
		m.setError("%v", katnotesErr(prog, "command", nil, err))
		return nil
	}
	return tea.ExecProcess(exec.Command(prog, "--open", key), func(err error) tea.Msg { return noteOpenedMsg{key, err} })
}

// noteOpened picks up what katnotes changed in todo.txt (say, a task
// checked in the note) once its TUI exits.
func (m *Model) noteOpened(msg noteOpenedMsg) {
	if msg.err != nil {
		m.setError("%s: %v", m.cfg.Katnotes.Command, msg.err)
		return
	}
	if m.stale() {
		keep := m.selected()
		id := ""
		if keep != nil {
			id, _ = keep.Tag("kn")
		}
		if err := m.load(); err != nil {
			m.setError("reloading todo.txt failed: %v", err)
			return
		}
		m.undo = nil
		var again *todo.Task
		for _, t := range m.tasks {
			if v, ok := t.Tag("kn"); ok && id != "" && v == id {
				again = t
			}
		}
		m.refresh(again)
		m.setStatus("back from %s; todo.txt reloaded", msg.key)
		return
	}
	m.setStatus("back from %s", msg.key)
}

func orUnknown(note string) string {
	if note == "" {
		return "a note"
	}
	return note
}
