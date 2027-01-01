package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestDefaultsMatchFile(t *testing.T) {
	c, errs := Parse(DefaultSettingsFile)
	if len(errs) != 0 {
		t.Fatalf("default.toml has problems: %v", errs)
	}
	if c.Theme != "default" || c.View.Sort != "priority" || !c.Tasks.AddCreationDate {
		t.Fatalf("unexpected defaults: %+v", c)
	}
	if filepath.Base(c.Files.Done) != "done.txt" || filepath.Dir(c.Files.Done) != filepath.Dir(c.Files.Todo) {
		t.Errorf("done = %q, todo = %q", c.Files.Done, c.Files.Todo)
	}
}

func TestDoneFollowsTodo(t *testing.T) {
	dir := t.TempDir() // an absolute path on every OS
	c, errs := Parse("[files]\ntodo = '" + filepath.Join(dir, "todo.txt") + "'\n")
	if want := filepath.Join(dir, "done.txt"); len(errs) != 0 || c.Files.Done != want {
		t.Fatalf("done = %q, want %q, errs %v", c.Files.Done, want, errs)
	}
}

func TestParseReportsAndResets(t *testing.T) {
	c, errs := Parse(`
bogus = 1
[view]
sort = "random"
line_numbers = true
[keys]
add = "n"
top = ["gg", "home"]
quit = 5
[filters]
week = "due:+1w"
`)
	msgs := ""
	for _, e := range errs {
		msgs += e.Error() + "\n"
	}
	for _, want := range []string{`unknown setting "bogus"`, `view.sort`, `keys.quit`} {
		if !strings.Contains(msgs, want) {
			t.Errorf("missing error %q in:\n%s", want, msgs)
		}
	}
	if c.View.Sort != "priority" || !c.View.LineNumbers {
		t.Errorf("view = %+v", c.View)
	}
	if got := c.Keys["add"]; len(got) != 1 || got[0] != "n" {
		t.Errorf("keys.add = %v", got)
	}
	if got := c.Keys["top"]; len(got) != 2 || got[0] != "gg" {
		t.Errorf("keys.top = %v", got)
	}
	if _, ok := c.Keys["quit"]; ok {
		t.Error("bad keys.quit kept")
	}
	if c.Filters["week"] != "due:+1w" {
		t.Errorf("filters = %v", c.Filters)
	}
}

func TestSyntaxErrorGivesDefaults(t *testing.T) {
	c, errs := Parse("theme = \n")
	if len(errs) != 1 || c.Theme != "default" {
		t.Fatalf("got %+v %v", c.Theme, errs)
	}
}

func TestSetValue(t *testing.T) {
	base := "# top comment\ntheme = \"default\"\n\n[view]\n# sort comment\nsort = \"priority\"\n\n# about filters\n[filters]\n# example = \"x\"\n"

	got := SetValue(base, "", "theme", `"nord"`)
	if !strings.Contains(got, "theme = \"nord\"\n") || strings.Contains(got, `"default"`) || !strings.Contains(got, "# top comment") {
		t.Errorf("replace top-level:\n%s", got)
	}

	got = SetValue(base, "view", "line_numbers", "true")
	if !strings.Contains(got, "sort = \"priority\"\nline_numbers = true\n\n# about filters") {
		t.Errorf("insert into table:\n%s", got)
	}

	got = SetValue(base, "filters", "work week", `"+Work"`)
	if !strings.HasSuffix(got, "# example = \"x\"\n\"work week\" = \"+Work\"\n") {
		t.Errorf("insert quoted key into last table:\n%s", got)
	}
	again := SetValue(got, "filters", "work week", `"+Home"`)
	if strings.Count(again, "work week") != 1 || !strings.Contains(again, `"+Home"`) {
		t.Errorf("replace quoted key:\n%s", again)
	}

	got = SetValue(base, "clipboard", "command", `"wl-copy"`)
	if !strings.HasSuffix(got, "\n\n[clipboard]\ncommand = \"wl-copy\"\n") {
		t.Errorf("append table:\n%s", got)
	}

	// Result must stay valid TOML that Parse accepts.
	c, errs := Parse(SetValue(DefaultSettingsFile, "filters", `odd "name"`, String(`say "hi" \ there`)))
	if len(errs) != 0 || c.Filters[`odd "name"`] != `say "hi" \ there` {
		t.Errorf("round trip: %v %v", c.Filters, errs)
	}
}

func TestUpdateAddsMissing(t *testing.T) {
	out, added, err := UpdateText("theme = \"nord\"\n\n[view]\nsort = \"due\"\n")
	if err != nil {
		t.Fatal(err)
	}
	if len(added) == 0 || !strings.Contains(out, "# line_numbers = false") || !strings.Contains(out, "[files]") {
		t.Errorf("added %v:\n%s", added, out)
	}
	if !strings.Contains(out, "theme = \"nord\"") || !strings.Contains(out, "sort = \"due\"") {
		t.Error("user settings lost")
	}
	if _, again, _ := UpdateText(out); len(again) != 0 {
		t.Errorf("second update added %v", again)
	}
}

func TestLoadCreates(t *testing.T) {
	p := filepath.Join(t.TempDir(), "sub", "config.toml")
	_, created, errs := Load(p)
	if !created || len(errs) != 0 {
		t.Fatalf("created=%v errs=%v", created, errs)
	}
	if b, _ := os.ReadFile(p); string(b) != DefaultSettingsFile {
		t.Error("written file differs from default")
	}
	if err := Save(p, "", "theme", `"gruvbox"`); err != nil {
		t.Fatal(err)
	}
	c, _, _ := Load(p)
	if c.Theme != "gruvbox" {
		t.Errorf("theme = %q after Save", c.Theme)
	}
}

func TestDefaultHidesCompleted(t *testing.T) {
	if !Defaults().View.HideCompleted {
		t.Error("completed tasks should be hidden by default")
	}
	c, errs := Parse("[view]\nsort = \"due\"\n")
	if len(errs) != 0 || !c.View.HideCompleted {
		t.Errorf("a config without hide_completed should hide them: %v", errs)
	}
	if !c.View.HideFuture {
		t.Error("tasks with a t: date to come should be hidden by default")
	}
}

func TestParseGUI(t *testing.T) {
	if d := Defaults(); d.GUI.FontFamily != "" || d.GUI.FontSize != DefaultFontSize || !d.GUI.CheckUpdates {
		t.Errorf("defaults: %+v", d.GUI)
	}
	c, errs := Parse("[gui]\nfont_family = \"  Fira Code, monospace \"\nfont_size = 18\ncheck_updates = false\n")
	if len(errs) > 0 || c.GUI.FontFamily != "Fira Code, monospace" || c.GUI.FontSize != 18 || c.GUI.CheckUpdates {
		t.Errorf("valid: %+v %v", c.GUI, errs)
	}
	c, errs = Parse("[gui]\nfont_family = \"x; color: red\"\nfont_size = 2\n")
	if len(errs) != 2 || c.GUI.FontFamily != "" || c.GUI.FontSize != DefaultFontSize {
		t.Errorf("invalid: %+v %v", c.GUI, errs)
	}
}

// The README's settings block must show every setting in default.toml.
func TestReadmeListsSettings(t *testing.T) {
	b, err := os.ReadFile("../../README.md")
	if err != nil {
		t.Skip(err)
	}
	// Git may check both files out with CRLF line endings on Windows.
	readme := strings.ReplaceAll(string(b), "\r\n", "\n")
	start := strings.Index(readme, "## Settings")
	end := strings.Index(readme[start:], "## Keys")
	block := readme[start : start+end]
	table := ""
	for _, line := range strings.Split(strings.ReplaceAll(DefaultSettingsFile, "\r\n", "\n"), "\n") {
		switch {
		case strings.HasPrefix(line, "["):
			table = strings.Trim(line, "[]")
			if !strings.Contains(block, line) {
				t.Errorf("README settings lack %s", line)
			}
		case len(line) > 0 && line[0] >= 'a' && line[0] <= 'z' && strings.Contains(line, " = "):
			key, _, _ := strings.Cut(line, " ")
			if !strings.Contains(block, "\n"+key+" ") {
				t.Errorf("README settings lack %s.%s", table, key)
			}
		}
	}
}

// Saving one setting keeps the rest of the file, comments and all.
func TestSaveKeepsTheRest(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.toml")
	const mine = "# my settings\ntheme = \"nord\" # dark\n\n[view]\nsort = \"due\"\n"
	os.WriteFile(p, []byte(mine), 0o600)
	if err := Save(p, "filters", "work", String("+Work due:+1w")); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(p)
	if !strings.HasPrefix(string(b), mine) {
		t.Errorf("the rest of the file changed:\n%s", b)
	}
	c, _, errs := Load(p)
	if len(errs) != 0 || c.Theme != "nord" || c.View.Sort != "due" || c.Filters["work"] != "+Work due:+1w" {
		t.Errorf("reloaded: theme %q sort %q filters %v errs %v", c.Theme, c.View.Sort, c.Filters, errs)
	}
}

// A settings file kept in a dotfiles repo and linked into place stays
// linked when katTasks saves a search or a theme.
func TestSaveKeepsSymlinkedSettings(t *testing.T) {
	dir := t.TempDir()
	real := filepath.Join(dir, "dotfiles", "config.toml")
	os.MkdirAll(filepath.Dir(real), 0o755)
	os.WriteFile(real, []byte("theme = \"nord\"\n"), 0o644)
	link := filepath.Join(dir, "katTasks", "config.toml")
	os.MkdirAll(filepath.Dir(link), 0o755)
	if err := os.Symlink(real, link); err != nil {
		t.Skip("can't make symlinks here:", err)
	}
	if err := Save(link, "", "theme", String("gruvbox")); err != nil {
		t.Fatal(err)
	}
	if st, _ := os.Lstat(link); st.Mode()&os.ModeSymlink == 0 {
		t.Fatal("config.toml is no longer a symlink")
	}
	if b, _ := os.ReadFile(real); !strings.Contains(string(b), `theme = "gruvbox"`) {
		t.Errorf("linked file:\n%s", b)
	}
}

func TestMakeLeavesExistingFile(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.toml")
	if created, err := Make(p); !created || err != nil {
		t.Fatalf("first Make: created %v, %v", created, err)
	}
	os.WriteFile(p, []byte("theme = \"nord\"\n"), 0o644)
	if created, err := Make(p); created || err != nil {
		t.Fatalf("second Make: created %v, %v", created, err)
	}
	if b, _ := os.ReadFile(p); string(b) != "theme = \"nord\"\n" {
		t.Errorf("Make overwrote the file: %q", b)
	}
}

func TestUpdateFile(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.toml")
	os.WriteFile(p, []byte("theme = \"nord\"\n"), 0o644)
	added, created, err := Update(p)
	if err != nil || created || len(added) == 0 {
		t.Fatalf("added %v created %v err %v", added, created, err)
	}
	c, _, errs := Load(p)
	if len(errs) != 0 || c.Theme != "nord" {
		t.Errorf("after update: theme %q errs %v", c.Theme, errs)
	}
	before, _ := os.ReadFile(p)
	if added, _, err := Update(p); err != nil || len(added) != 0 {
		t.Errorf("second update added %v (%v)", added, err)
	}
	if after, _ := os.ReadFile(p); string(after) != string(before) {
		t.Error("second update changed the file")
	}

	// A missing file is created, as by Make.
	q := filepath.Join(t.TempDir(), "new.toml")
	if _, created, err := Update(q); !created || err != nil {
		t.Errorf("missing file: created %v, %v", created, err)
	}
}

// [katnotes] programs: bare names stay for $PATH, paths are expanded.
func TestKatnotesPrograms(t *testing.T) {
	home, _ := os.UserHomeDir()
	// A full path on this OS: /opt/kn/kn isn't one on Windows (no drive).
	abs := filepath.Join(t.TempDir(), "kn")
	cases := map[string]string{
		"":             "katnotes",
		"  katnotes  ": "katnotes",
		"kn":           "kn",
		"~/bin/kn":     filepath.Join(home, "bin/kn"),
		abs:            abs,
	}
	for in, want := range cases {
		if got := program(in, "katnotes"); got != want {
			t.Errorf("program(%q) = %q, want %q", in, got, want)
		}
	}
	if got := program("./kn", "katnotes"); !filepath.IsAbs(got) {
		t.Errorf("./kn = %q, want an absolute path", got)
	}
}

func TestParseWatch(t *testing.T) {
	for _, tc := range []struct {
		toml string
		want time.Duration
		bad  bool
	}{
		{"", DefaultWatch, false},
		{"watch = false", 0, false},
		{"watch = true", DefaultWatch, false},
		{`watch = "30s"`, 30 * time.Second, false},
		{`watch = "0m"`, 0, false},
		{`watch = "soon"`, DefaultWatch, true},
		{`watch = "10ms"`, DefaultWatch, true},
		{"watch = 5", DefaultWatch, true},
	} {
		c, errs := Parse("[files]\n" + tc.toml + "\n")
		if c.Files.WatchEvery != tc.want || (len(errs) > 0) != tc.bad {
			t.Errorf("%s: every %v, errs %v; want %v, bad %v", tc.toml, c.Files.WatchEvery, errs, tc.want, tc.bad)
		}
	}
}

func TestDateFormat(t *testing.T) {
	c, errs := Parse("[view]\ndate_format = \"MM/DD/YYYY\"\nstart_filter = \"due:12/31/2026\"\n[filters]\nx = \"-due:1/2/2027\"\n")
	if len(errs) != 0 || c.View.Dates.Pattern() != "MM/DD/YYYY" || c.View.StartFilter != "due:2026-12-31" || c.Filters["x"] != "-due:2027-01-02" {
		t.Errorf("%+v %v %v", c.View, c.Filters, errs)
	}
	c, errs = Parse("[view]\ndate_format = \"mm/dd\"\n")
	if len(errs) != 1 || !strings.Contains(errs[0].Error(), "view.date_format") || !c.View.Dates.IsDefault() || c.View.DateFormat != "" {
		t.Errorf("bad format: %+v %v", c.View, errs)
	}
}
