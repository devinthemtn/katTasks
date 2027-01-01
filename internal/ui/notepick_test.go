package ui

import (
	"os"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

// drain runs cmd and what it leads to, as Bubble Tea would.
func drain(m Model, cmd tea.Cmd) Model {
	if cmd == nil {
		return m
	}
	switch msg := cmd().(type) {
	case nil:
	case tea.BatchMsg:
		for _, c := range msg {
			m = drain(m, c)
		}
	default:
		m, cmd = update(m, msg)
		m = drain(m, cmd)
	}
	return m
}

func enter(m Model) (Model, tea.Cmd) { return update(m, tea.KeyMsg{Type: tea.KeyEnter}) }

// noteModel has text typed in the add popup and the note: list open on it.
func noteModel(t *testing.T, text string) (m Model, prog, log string) {
	t.Helper()
	prog, log = fakeKatnotes(t)
	m = scriptModel(t, nil)
	m.cfg.Katnotes.Command = prog
	m.startAdd()
	m = openNotes(t, typeText(m, text+" note"))
	return m, prog, log
}

func openNotes(t *testing.T, m Model) Model {
	t.Helper()
	m, cmd := update(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(":")})
	if m.notePick == nil || !m.notePick.loading {
		t.Fatalf("note: didn't open the list: %+v", m.notePick)
	}
	return drain(m, cmd)
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return string(b)
}

func TestNoteNew(t *testing.T) {
	m, _, log := noteModel(t, "Buy seeds")
	if n := len(m.notePick.rows); n != 3 {
		t.Fatalf("%d rows: %+v", n, m.notePick.rows)
	}
	m = typeText(m, "Garden plans")
	if r := m.notePick.rows; len(r) != 1 || r[0].name != `Create "Garden plans"` {
		t.Fatalf("rows %+v", r)
	}
	if v := m.View(); !strings.Contains(v, `Create "Garden plans"`) {
		t.Errorf("view lacks the row:\n%s", v)
	}
	if in := m.Snapshot().Input; in.Note == nil || in.Note.Query != "Garden plans" || len(in.Note.Rows) != 1 {
		t.Errorf("snapshot %+v", in.Note)
	}
	m, _ = enter(m)
	if m.notePick != nil || m.input.Value() != "Buy seeds " {
		t.Fatalf("after picking: %q", m.input.Value())
	}
	if v := m.View(); !strings.Contains(v, "⇄ new note: Garden plans") {
		t.Errorf("view lacks the choice:\n%s", v)
	}
	if strings.Contains(readFile(t, log), "new") {
		t.Fatal("created before saving")
	}
	m, cmd := enter(m)
	m = drain(m, cmd)
	if !strings.Contains(readFile(t, log), "--json new --no-edit -- Garden plans") {
		t.Errorf("args:\n%s", readFile(t, log))
	}
	if got := readFile(t, m.cfg.Files.Todo); got != "Old task\nBuy seeds kn:abc123 note:page/new-page\n" {
		t.Errorf("todo.txt %q", got)
	}
	if m.statusErr || m.status != "linked to page/new-page · o opens it" {
		t.Errorf("status %q", m.status)
	}
	if s := m.selected(); s == nil || !strings.HasPrefix(s.String(), "Buy seeds") {
		t.Errorf("cursor on %v", s)
	}
}

func TestNoteExistingAndToday(t *testing.T) {
	for query, want := range map[string]string{"HOUSE": "page/house", "": "today", "journal": "today"} {
		m, _, log := noteModel(t, "Fix tap")
		m = typeText(m, query)
		m, _ = enter(m)
		m, cmd := enter(m)
		drain(m, cmd)
		got := readFile(t, log)
		if !strings.Contains(got, "--to "+want+" -- Fix tap") || strings.Contains(got, "new --no-edit") {
			t.Errorf("%q: args\n%s", query, got)
		}
	}
	m, _, _ := noteModel(t, "Paint")
	m = typeText(m, "house")
	if len(m.notePick.rows) != 1 {
		t.Errorf("offers to create a page that exists: %+v", m.notePick.rows)
	}
}

func TestNoteCancel(t *testing.T) {
	m, _, log := noteModel(t, "Fix tap")
	m = press(typeText(m, "zzz"), tea.KeyEsc)
	if m.mode != modeAdd || m.notePick != nil || m.noteFor != nil || m.input.Value() != "Fix tap " {
		t.Fatalf("esc: %q %v", m.input.Value(), m.noteFor)
	}
	// Choose one, change it to none, then choose again and give up.
	m = openNotes(t, typeText(m, "note"))
	m, _ = enter(m)
	m = openNotes(t, typeText(m, "note"))
	if m.notePick.rows[0].name != "No note" || m.notePick.idx != 1 {
		t.Fatalf("rows %+v", m.notePick.rows)
	}
	m = press(press(m, tea.KeyUp), tea.KeyEnter)
	if m.noteFor != nil {
		t.Fatal("No note kept the note")
	}
	m = openNotes(t, typeText(m, "note"))
	m, _ = enter(typeText(m, "zzz"))
	m = press(m, tea.KeyEsc)
	if m.mode != modeNormal {
		t.Fatal("still typing")
	}
	m.startAdd()
	if m.noteFor != nil {
		t.Error("the next task got the note")
	}
	if got := readFile(t, log); strings.Contains(got, "new") || strings.Contains(got, "import") {
		t.Errorf("args\n%s", got)
	}
}

func TestNoteSpaceKeepsWord(t *testing.T) {
	m, _, _ := noteModel(t, "Send")
	m = typeText(m, " to Al")
	if m.notePick != nil || m.input.Value() != "Send note: to Al" {
		t.Errorf("%q", m.input.Value())
	}
}

func TestNotePickedFromSuggestionAndPaste(t *testing.T) {
	prog, _ := fakeKatnotes(t)
	m := scriptModel(t, nil)
	m.cfg.Katnotes.Command = prog
	m.startAdd()
	m, cmd := update(typeText(m, "Call not"), tea.KeyMsg{Type: tea.KeyTab})
	m = drain(m, cmd)
	if m.notePick == nil {
		t.Fatal("tab on not didn't open the list")
	}
	m, _ = update(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("Roof repair"), Paste: true})
	if m.notePick.query != "Roof repair" || strings.Contains(m.input.Value(), "Roof") {
		t.Errorf("paste: query %q line %q", m.notePick.query, m.input.Value())
	}
}

func TestNoteLateList(t *testing.T) {
	prog, _ := fakeKatnotes(t)
	m := scriptModel(t, nil)
	m.cfg.Katnotes.Command = prog
	m.startAdd()
	m, cmd := update(typeText(m, "note"), tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(":")})
	m, _ = enter(m) // nothing to pick yet
	if m.notePick == nil {
		t.Fatal("enter closed the list while it was loading")
	}
	m = drain(press(m, tea.KeyEsc), cmd)
	if m.notePick != nil || m.mode != modeAdd {
		t.Error("a late list opened the picker")
	}
}

func TestNoteEditUnchanged(t *testing.T) {
	prog, _ := fakeKatnotes(t)
	m := scriptModel(t, nil)
	m.cfg.Katnotes.Command = prog
	m, _ = enter(m)
	m = openNotes(t, typeText(m, " note"))
	m, _ = enter(typeText(m, "house"))
	m, cmd := enter(m)
	m = drain(m, cmd)
	if got := readFile(t, m.cfg.Files.Todo); got != "Old task kn:abc123 note:page/house\n" {
		t.Errorf("todo.txt %q", got)
	}
	// Linked now: note: says so instead of opening.
	m, _ = enter(m)
	m = typeText(m, " note:")
	if m.notePick != nil || !strings.Contains(m.View(), "already linked to page/house") {
		t.Errorf("relink: %+v\n%s", m.notePick, m.View())
	}
}

func TestNoteFailures(t *testing.T) {
	for flag, want := range map[string]string{
		".failnew":    "note already exists",
		".failimport": "page/new-page created, but not linked",
	} {
		m, prog, _ := noteModel(t, "Fix tap")
		os.WriteFile(prog+flag, nil, 0o644)
		m, _ = enter(typeText(m, "zzz"))
		m, cmd := enter(m)
		m = drain(m, cmd)
		if !m.statusErr || !strings.Contains(m.status, want) {
			t.Errorf("%s: %q", flag, m.status)
		}
		if got := readFile(t, m.cfg.Files.Todo); got != "Old task\nFix tap\n" {
			t.Errorf("%s: todo.txt %q", flag, got)
		}
	}

	// Not saved, so nothing is created.
	m, _, log := noteModel(t, "Fix tap")
	m, _ = enter(typeText(m, "zzz"))
	os.WriteFile(m.cfg.Files.Todo, []byte("Someone else's much longer change\n"), 0o644)
	m, cmd := enter(m)
	if cmd != nil || !m.statusErr || strings.Contains(readFile(t, log), "new") {
		t.Errorf("failed save: %q", m.status)
	}

	m = scriptModel(t, nil)
	m.cfg.Katnotes.Command = t.TempDir() + "/none"
	m.startAdd()
	m = openNotes(t, typeText(m, "note"))
	if !strings.Contains(m.Snapshot().Input.Note.Message, "set [katnotes] command") {
		t.Errorf("no katnotes: %+v", m.Snapshot().Input.Note)
	}
}

// An edit begun while katnotes was still linking survives the reload.
func TestNoteLinkedWhileEditing(t *testing.T) {
	for _, same := range []bool{true, false} {
		m, _, _ := noteModel(t, "Fix tap")
		m, _ = enter(typeText(m, "zzz"))
		m, cmd := enter(m)
		for i, v := range m.visible {
			if (v.String() == "Fix tap") == same {
				m.cursor = i
			}
		}
		m, _ = enter(m)
		m = typeText(m, " now")
		m = drain(m, cmd)
		if m.mode != modeEdit {
			t.Fatalf("mode %v", m.mode)
		}
		m, _ = enter(m)
		want := "Old task now\nFix tap kn:abc123 note:page/new-page\n"
		if same {
			want = "Old task\nFix tap now kn:abc123 note:page/new-page\n"
		}
		if got := readFile(t, m.cfg.Files.Todo); got != want {
			t.Errorf("same=%v: todo.txt %q (%s)", same, got, m.status)
		}
	}
}

func TestOpenNoteKeyAndHint(t *testing.T) {
	prog, _ := fakeKatnotes(t)
	m := scriptModel(t, nil)
	m.cfg.Katnotes.Command = prog
	hint := func() bool {
		for _, s := range m.footerSegs()[1] {
			if s.Action == "open_note" {
				return true
			}
		}
		return false
	}
	if hint() {
		t.Error("hint on an unlinked task")
	}
	m = typeText(m, "o")
	if !strings.Contains(m.status, "isn't linked") {
		t.Errorf("o: %q", m.status)
	}
	os.WriteFile(m.cfg.Files.Todo, []byte("Old task kn:abc123 note:page/house\n"), 0o644)
	if err := m.load(); err != nil {
		t.Fatal(err)
	}
	m.status = ""
	if !hint() || !strings.Contains(m.View(), "open note") {
		t.Error("no hint on a linked task")
	}
	if _, cmd := update(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("o")}); cmd == nil {
		t.Error("o didn't open the note")
	}
}

func TestHeadlessNote(t *testing.T) {
	m, prog, log := noteModel(t, "Fix tap")
	h := NewHeadless(m, HeadlessOptions{})
	if s := h.Pick(2, true); s.Input.Note != nil || !strings.HasPrefix(s.Input.NoteLine, "note: ") {
		t.Fatalf("pick: %+v", s.Input)
	}
	h.Key("esc")
	os.WriteFile(m.cfg.Files.Todo, []byte("Old task kn:abc123 note:page/house\n"), 0o644)
	h.Key("r")
	h.m.cfg.Katnotes.GUICommand = prog
	s := h.OpenNote(0)
	if len(s.Footer[0]) == 0 || !strings.Contains(s.Footer[0][0].Text, "opened page/house") {
		t.Errorf("footer %+v", s.Footer[0])
	}
	for i := 0; i < 100 && !strings.Contains(readFile(t, log), "--open page/house"); i++ {
		time.Sleep(20 * time.Millisecond) // it runs on its own; let it finish
	}
	if got := readFile(t, log); !strings.Contains(got, "--open page/house") {
		t.Errorf("args\n%s", got)
	}
}

// quits reports whether cmd is tea.Quit.
func quits(cmd tea.Cmd) bool {
	if cmd == nil {
		return false
	}
	_, ok := cmd().(tea.QuitMsg)
	return ok
}

// Quitting while katnotes is still linking waits for it, so a new note
// isn't left without its task. A second q doesn't wait.
func TestQuitWaitsForLink(t *testing.T) {
	q := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("q")}
	start := func() (Model, tea.Cmd) {
		m, _, _ := noteModel(t, "Fix tap")
		m, _ = enter(typeText(m, "zzz"))
		return enter(m)
	}

	m, link := start()
	m, cmd := update(m, q)
	if quits(cmd) || !strings.Contains(m.status, "q again") {
		t.Fatalf("q didn't wait for the link: %q", m.status)
	}
	if _, cmd = update(m, link()); !quits(cmd) {
		t.Error("didn't quit once linked")
	}
	if _, cmd = update(m, q); !quits(cmd) {
		t.Error("a second q didn't quit")
	}

	m, _ = start()
	m, _ = update(m, q)
	m, cmd = update(m, noteLinkedMsg{err: os.ErrPermission})
	if quits(cmd) || !m.statusErr {
		t.Errorf("quit without showing the error: %q", m.status)
	}
	if _, cmd = update(m, q); !quits(cmd) {
		t.Error("q after the error didn't quit")
	}

	// Going on working instead cancels the quit.
	m, link = start()
	m, _ = update(m, q)
	m, _ = update(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("j")})
	m, cmd = update(m, link())
	if quits(cmd) {
		t.Error("quit though another key was pressed")
	}
	if _, cmd = update(m, q); !quits(cmd) {
		t.Error("q with nothing linking didn't quit")
	}
}

// A task with the same text that was linked before isn't taken for the one
// just linked.
func TestNoteLinkedSameText(t *testing.T) {
	m, _, _ := noteModel(t, "Fix tap")
	m, _ = enter(typeText(m, "zzz"))
	m, cmd := enter(m)
	m = drain(m, cmd)
	m.startAdd()
	m = openNotes(t, typeText(m, "Fix tap note"))
	m, _ = enter(typeText(m, "zzz"))
	m, cmd = enter(m)
	for i, v := range m.visible {
		if v.String() == "Fix tap" {
			m.cursor = i
		}
	}
	m, _ = enter(m)
	m = typeText(m, " now")
	m = drain(m, cmd)
	m, _ = enter(m)
	tags := " kn:abc123 note:page/new-page\n"
	want := "Old task\nFix tap" + tags + "Fix tap now" + tags
	if got := readFile(t, m.cfg.Files.Todo); got != want {
		t.Errorf("todo.txt %q, want %q (%s)", got, want, m.status)
	}
}
