package ui

import (
	"strconv"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/devinthemtn/katTasks/internal/script"
)

// A /name script that calls kat.choose opens this list over the task
// popup. Picking (or cancelling) runs the script again from the start with
// the answer, so a script can ask several questions in a row.

type scriptChoice struct {
	s          script.Script
	start, end int      // the /name word, in runes of the input
	answers    []string // earlier picks, in kat.choose call order
	prompt     string
	options    []string
	idx        int
	submit     bool   // opened by enter: save the task once it's answered
	typedHint  string // set when digits are typed: what they mean ("minutes")
	typed      string // the digits typed so far
}

func (m *Model) openChoice(s script.Script, start, end int, answers []string, c *script.Choice) {
	m.choice = &scriptChoice{
		s: s, start: start, end: end, answers: answers,
		prompt: c.Prompt, options: c.Options, typedHint: c.Typed,
	}
	m.sugg = nil
}

// choiceKey handles a key while the choice list is open. Besides ↑↓ and
// enter, a digit picks that row and a letter picks the only option that
// starts with it, so "/pri" then "b" sets (B). In a list that takes typing
// (kat.choose's typed), digits are typed instead, and enter answers with
// them.
func (m *Model) choiceKey(k string) tea.Cmd {
	c := m.choice
	if c.typedHint != "" {
		switch {
		case len(k) == 1 && k[0] >= '0' && k[0] <= '9' && len(c.typed) < 6:
			c.typed += k
			return nil
		case k == "backspace" && c.typed != "":
			c.typed = c.typed[:len(c.typed)-1]
			return nil
		case k == "esc" && c.typed != "": // a second esc cancels
			c.typed = ""
			return nil
		case (k == "enter" || k == "tab") && c.typed != "":
			return m.answerChoice(c.typed)
		}
	}
	switch k {
	case "esc":
		return m.answerChoice("")
	case "enter", "tab":
		return m.answerChoice(c.options[c.idx])
	case "down", "j", "ctrl+n":
		c.idx = (c.idx + 1) % len(c.options)
		return nil
	case "up", "k", "ctrl+p", "shift+tab":
		c.idx = (c.idx - 1 + len(c.options)) % len(c.options)
		return nil
	}
	if n, err := strconv.Atoi(k); err == nil && n >= 1 && n <= len(c.options) {
		return m.answerChoice(c.options[n-1])
	}
	if len([]rune(k)) == 1 {
		hit := -1
		for i, o := range c.options {
			if strings.HasPrefix(strings.ToLower(o), strings.ToLower(k)) {
				if hit >= 0 {
					return nil // more than one; use the arrows
				}
				hit = i
			}
		}
		if hit >= 0 {
			return m.answerChoice(c.options[hit])
		}
	}
	return nil
}

// answerChoice closes the list and runs the script again with ans ("" for
// cancel).
func (m *Model) answerChoice(ans string) tea.Cmd {
	c := m.choice
	m.choice = nil
	answers := append(append([]string(nil), c.answers...), ans)
	ok := m.runInlineScriptWith(c.s, c.start, c.end, answers)
	if m.choice != nil { // it asked another question
		m.choice.submit = c.submit
		return nil
	}
	m.updateSuggestions()
	if ok && c.submit && m.expandScripts() {
		if m.choice != nil { // another /name word asked something
			m.choice.submit = true
			return nil
		}
		return m.submitInput()
	}
	return nil
}

// viewChoice draws the list for the task popup, w cells wide.
func (m Model) viewChoice(w int) []string {
	c := m.choice
	lines := []string{m.st.prompt.Render(ansi.Truncate(c.prompt, w, "…")), ""}
	for i, o := range c.options {
		row := " " + strconv.Itoa(i+1) + "  " + o + " "
		if c.typedHint != "" { // digits type, so don't number the rows
			row = " " + o + " "
		}
		if i == c.idx {
			lines = append(lines, m.st.suggestOn.Render(ansi.Truncate(row, w, "…")))
		} else {
			lines = append(lines, m.st.suggest.Render(ansi.Truncate(row, w, "…")))
		}
	}
	key := func(k string) string { return m.st.helpKey.Render(k) }
	if c.typedHint != "" {
		typed := m.st.faint.Render("or type " + c.typedHint)
		if c.typed != "" {
			typed = m.st.suggestOn.Render(" "+c.typed+" ") + m.st.faint.Render(" "+c.typedHint+" · enter sets it")
		}
		lines = append(lines, "", ansi.Truncate(typed, w, "…"))
	}
	lines = append(lines, "", ansi.Truncate(key("↑↓")+m.st.faint.Render(" choose · ")+
		key("enter")+m.st.faint.Render(" pick · ")+key("esc")+m.st.faint.Render(" cancel"), w, "…"))
	return lines
}
