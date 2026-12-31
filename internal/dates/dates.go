// Package dates shows and reads dates in the format the user chose
// (view.date_format). todo.txt itself always has YYYY-MM-DD: Localize turns
// a line from the file into what the user sees and edits, and Canonical
// turns what they typed back.
package dates

import (
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/devinthemtn/katTasks/internal/todo"
)

// Presets are the patterns the picker offers.
var Presets = []string{"YYYY-MM-DD", "MM/DD/YYYY", "DD/MM/YYYY", "DD.MM.YYYY", "D MMM YYYY", "MMM D, YYYY"}

// Format is a date format. The zero Format is the default: badges such as
// "Dec 31", and YYYY-MM-DD in tags.
type Format struct {
	pattern string
	show    string // Go layout for display
	tag     string // and in a tag's value, which can't have a space
	read    string // tag, with leading zeros optional
}

// tokens are the parts a pattern can have, longest first, with their Go
// layouts.
var tokens = []struct {
	name, layout, loose string
	part                byte
}{
	{"YYYY", "2006", "2006", 'y'},
	{"YY", "06", "06", 'y'},
	{"MMMM", "January", "January", 'm'},
	{"MMM", "Jan", "Jan", 'm'},
	{"MM", "01", "1", 'm'},
	{"M", "1", "1", 'm'},
	{"DD", "02", "2", 'd'},
	{"D", "2", "2", 'd'},
}

// New reads a pattern such as "MM/DD/YYYY" or "D MMM YYYY". An empty one is
// the default Format.
func New(pattern string) (Format, error) {
	pattern = strings.TrimSpace(pattern)
	if pattern == "" {
		return Format{}, nil
	}
	var show, tag, read strings.Builder
	order := ""
	fixed, touching := true, false // for tokens with nothing between them
	last := false                  // the previous thing was a token
	for rest := pattern; rest != ""; {
		if strings.ContainsRune(" -/.,", rune(rest[0])) {
			c := rest[0]
			show.WriteByte(c)
			if c == ' ' {
				c = '-'
			}
			if c != ',' {
				tag.WriteByte(c)
				read.WriteByte(c)
			}
			rest, last = rest[1:], false
			continue
		}
		found := false
		for _, k := range tokens {
			after, ok := strings.CutPrefix(rest, k.name)
			if !ok {
				continue
			}
			if strings.IndexByte(order, k.part) >= 0 {
				return Format{}, errors.New("want the year, month and day once each")
			}
			order += string(k.part)
			show.WriteString(k.layout)
			tag.WriteString(k.layout)
			read.WriteString(k.loose)
			fixed = fixed && len(k.name)%2 == 0 && k.name != "MMMM"
			touching = touching || last
			rest, last, found = after, true, true
			break
		}
		if !found {
			r := []rune(rest)[0]
			return Format{}, fmt.Errorf("%q isn't part of a date format; use YYYY YY MMMM MMM MM M DD D and space - / . ,", string(r))
		}
	}
	if len(order) != 3 {
		return Format{}, errors.New("want a year, a month and a day, such as MM/DD/YYYY")
	}
	f := Format{pattern: pattern, show: show.String(), tag: tag.String(), read: read.String()}
	// Without the commas, parts can touch in a tag that don't in the pattern.
	if strings.Contains(pattern, ",") {
		if _, err := New(strings.ReplaceAll(pattern, ",", "")); err != nil {
			return Format{}, err
		}
	}
	if touching {
		if !fixed {
			return Format{}, errors.New("parts with nothing between them must be YYYY, YY, MM or DD")
		}
		f.read = f.tag // every digit counts
	}
	if f.read == "2006-2-1" {
		return Format{}, errors.New("YYYY-DD-MM can't be told apart from YYYY-MM-DD")
	}
	return f, nil
}

// Pattern is what New was given; "" for the default.
func (f Format) Pattern() string { return f.pattern }

// IsDefault reports whether no format was chosen.
func (f Format) IsDefault() bool { return f.pattern == "" }

// Name is the pattern as messages give it.
func (f Format) Name() string {
	if f.IsDefault() {
		return "YYYY-MM-DD"
	}
	return f.pattern
}

// Show is t in the user's format, or in the Go layout def without one.
func (f Format) Show(t time.Time, def string) string {
	if f.IsDefault() {
		return t.Format(def)
	}
	return t.Format(f.show)
}

// Tag is t as a tag's value is shown and typed.
func (f Format) Tag(t time.Time) string {
	iso := t.Format(todo.DateLayout)
	if f.IsDefault() {
		return iso
	}
	s := t.Format(f.tag)
	// A year that YY can't tell from another one stays whole.
	if d, ok := f.ParseTag(s); !ok || d.Format(todo.DateLayout) != iso {
		return iso
	}
	return s
}

// ParseTag reads a date typed in a tag, in the user's format or YYYY-MM-DD.
func (f Format) ParseTag(s string) (time.Time, bool) {
	if !f.IsDefault() {
		if d, err := time.ParseInLocation(f.read, s, time.Local); err == nil {
			return d, true
		}
	}
	d, err := time.ParseInLocation(todo.DateLayout, s, time.Local)
	return d, err == nil
}

// ParseAlarm is todo.ParseAlarm, taking the date in the user's format too.
func (f Format) ParseAlarm(v string) (time.Time, bool) {
	return todo.ParseAlarm(f.timed(v, f.toISO))
}

// FormatAlarm is todo.FormatAlarm with the date in the user's format.
func (f Format) FormatAlarm(t time.Time) string {
	return f.timed(todo.FormatAlarm(t), f.fromISO)
}

// Localize rewrites the dates of a todo.txt line (or a search) in the
// user's format: those of its due:, t:, alarm: and alert: tags, and the
// first header dates at its start, the completion and creation dates.
func (f Format) Localize(line string, header int) string { return f.rewrite(line, header, f.fromISO) }

// Canonical undoes Localize, for a line the user has typed or edited. Dates
// that are already YYYY-MM-DD, and words that aren't dates, stay as they are.
func (f Format) Canonical(line string, header int) string { return f.rewrite(line, header, f.toISO) }

// HeaderDates is how many dates t's line starts with.
func HeaderDates(t *todo.Task) int {
	n := 0
	if t.Done && !t.Completed.IsZero() {
		n++
	}
	if !t.Created.IsZero() {
		n++
	}
	return n
}

func (f Format) toISO(s string) string {
	if d, ok := f.ParseTag(s); ok {
		return d.Format(todo.DateLayout)
	}
	return s
}

func (f Format) fromISO(s string) string {
	if d, err := time.ParseInLocation(todo.DateLayout, s, time.Local); err == nil {
		return f.Tag(d)
	}
	return s
}

// timed applies conv to the date of an alarm: value, before its last T.
func (f Format) timed(v string, conv func(string) string) string {
	if i := strings.LastIndexByte(v, 'T'); i >= 0 {
		return conv(v[:i]) + v[i:]
	}
	return conv(v)
}

func (f Format) rewrite(line string, header int, conv func(string) string) string {
	if f.IsDefault() {
		return line
	}
	var b strings.Builder
	first := true
	for line != "" {
		i := strings.IndexFunc(line, unicode.IsSpace)
		if i == 0 {
			_, n := utf8.DecodeRuneInString(line)
			b.WriteString(line[:n])
			line = line[n:]
			continue
		}
		if i < 0 {
			i = len(line)
		}
		w := line[:i]
		line = line[i:]
		switch {
		case header > 0 && (first && w == "x" || len(w) == 3 && w[0] == '(' && w[2] == ')'):
			b.WriteString(w)
		case header > 0:
			c := conv(w)
			if _, err := time.Parse(todo.DateLayout, w); c == w && err != nil {
				header = 0 // the text has begun
				b.WriteString(f.word(w, conv))
			} else {
				header--
				b.WriteString(c)
			}
		default:
			b.WriteString(f.word(w, conv))
		}
		first = false
	}
	return b.String()
}

// word rewrites one word if it's a date tag. A search's leading "-" is kept.
func (f Format) word(w string, conv func(string) string) string {
	k, v, ok := strings.Cut(w, ":")
	if !ok || v == "" {
		return w
	}
	switch strings.ToLower(strings.TrimPrefix(k, "-")) {
	case "due", "t":
		return k + ":" + conv(v)
	case "alarm", "alert":
		return k + ":" + f.timed(v, conv)
	}
	return w
}
