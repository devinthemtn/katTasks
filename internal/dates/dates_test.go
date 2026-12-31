package dates

import (
	"testing"
	"time"

	"github.com/devinthemtn/katTasks/internal/todo"
)

func must(t testing.TB, p string) Format {
	t.Helper()
	f, err := New(p)
	if err != nil {
		t.Fatalf("New(%q): %v", p, err)
	}
	return f
}

func TestShowAndTag(t *testing.T) {
	d := time.Date(2027, 1, 5, 0, 0, 0, 0, time.Local)
	for p, want := range map[string][2]string{
		"":              {"Jan 5", "2027-01-05"},
		"YYYY-MM-DD":    {"2027-01-05", "2027-01-05"},
		"MM/DD/YYYY":    {"01/05/2027", "01/05/2027"},
		"DD/MM/YYYY":    {"05/01/2027", "05/01/2027"},
		"DD.MM.YYYY":    {"05.01.2027", "05.01.2027"},
		"D MMM YYYY":    {"5 Jan 2027", "5-Jan-2027"},
		"MMM D, YYYY":   {"Jan 5, 2027", "Jan-5-2027"},
		"MMMM D, YYYY":  {"January 5, 2027", "January-5-2027"},
		"M/D/YY":        {"1/5/27", "1/5/27"},
		"YYYYMMDD":      {"20270105", "20270105"},
		" DD-MM-YYYY  ": {"05-01-2027", "05-01-2027"},
	} {
		f := must(t, p)
		if s := f.Show(d, "Jan 2"); s != want[0] {
			t.Errorf("%q Show = %q, want %q", p, s, want[0])
		}
		if s := f.Tag(d); s != want[1] {
			t.Errorf("%q Tag = %q, want %q", p, s, want[1])
		}
		for _, in := range []string{want[1], "2027-01-05"} {
			if got, ok := f.ParseTag(in); !ok || !got.Equal(d) {
				t.Errorf("%q ParseTag(%q) = %v %v", p, in, got, ok)
			}
		}
	}
}

func TestBadPatterns(t *testing.T) {
	for _, p := range []string{"YYYY", "MM/DD", "YYYY-DD-MM", "YYYY-D-M", "YYYY DD MM", "DMYYYY", "DDMMMYYYY",
		"MM/DD/YYYY/DD", "mm/dd/yyyy", "YYYY_MM_DD", "DD:MM:YYYY", "MMMMM D YYYY", "D,M,YYYY", "YYYY年M月D日"} {
		if f, err := New(p); err == nil {
			t.Errorf("New(%q) accepted: %+v", p, f)
		}
	}
}

func TestLoosePadding(t *testing.T) {
	f := must(t, "MM/DD/YYYY")
	for in, want := range map[string]string{
		"1/5/2027": "2027-01-05", "01/05/2027": "2027-01-05", "12/31/2026": "2026-12-31",
		"31/12/2026": "31/12/2026", "2/30/2027": "2/30/2027", "fri": "fri", "+3d": "+3d",
	} {
		if got := f.Canonical("due:"+in, 0); got != "due:"+want {
			t.Errorf("%q → %q, want %q", in, got, want)
		}
	}
}

// YY can't write 2105, so it isn't shortened into 2005.
func TestShortYearNeverChangesDate(t *testing.T) {
	f := must(t, "MM/DD/YY")
	if got := f.Localize("due:2105-01-02 t:2026-01-02", 0); got != "due:2105-01-02 t:01/02/26" {
		t.Error(got)
	}
}

func TestLines(t *testing.T) {
	us, long := must(t, "MM/DD/YYYY"), must(t, "D MMM YYYY")
	for _, c := range []struct {
		f         Format
		header    int
		iso, mine string
	}{
		{us, 1, "(A) 2026-11-18 Pay  rent due:2026-12-01 +Home", "(A) 11/18/2026 Pay  rent due:12/01/2026 +Home"},
		{us, 2, "x 2026-11-19 2026-11-18 Done t:2026-11-01", "x 11/19/2026 11/18/2026 Done t:11/01/2026"},
		{us, 1, "x 2026-11-19 2026-11-18 Done", "x 11/19/2026 2026-11-18 Done"},
		{us, 0, "alarm:2026-12-01T0730 alert:2026-12-01T07:30 x:2026-12-01", "alarm:12/01/2026T0730 alert:12/01/2026T07:30 x:2026-12-01"},
		{long, 0, "a alarm:2026-10-01T0730", "a alarm:1-Oct-2026T0730"},
		{us, 0, "-due:2026-12-01 due:+1w due:none", "-due:12/01/2026 due:+1w due:none"},
		{us, 0, "see http://x.y/due:1 at:930", "see http://x.y/due:1 at:930"},
	} {
		if got := c.f.Localize(c.iso, c.header); got != c.mine {
			t.Errorf("Localize(%q) = %q, want %q", c.iso, got, c.mine)
		}
		if got := c.f.Canonical(c.mine, c.header); got != c.iso {
			t.Errorf("Canonical(%q) = %q, want %q", c.mine, got, c.iso)
		}
	}
	if got := us.Canonical("12/31/2026 party 1/2/2027", 0); got != "12/31/2026 party 1/2/2027" {
		t.Errorf("text changed: %q", got)
	}
	if got := us.Canonical("(A) Party 12/31/2026", 1); got != "(A) Party 12/31/2026" {
		t.Errorf("text after a removed header changed: %q", got)
	}
}

// Editing a task without changing it must give back the same line.
func FuzzRoundTrip(f *testing.F) {
	f.Add("x 2026-11-19 2026-11-18 Done due:2105-01-01 alarm:2026-12-01T0730")
	f.Add("(A) 0001-01-01 due:0099-02-03\tt:9999-12-31  x")
	f.Fuzz(func(t *testing.T, line string) {
		task := todo.Parse(line)
		iso := task.String()
		n := HeaderDates(task)
		for _, p := range append([]string{"M/D/YY", "YYYYMMDD", "YYYY/DD/MM", "MMMM D, YYYY"}, Presets...) {
			fm := must(t, p)
			// A tag already in the user's format becomes a real date.
			want := fm.Canonical(iso, n)
			if got := fm.Canonical(fm.Localize(iso, n), n); got != want {
				t.Errorf("%s: %q → %q, want %q", p, iso, got, want)
			}
		}
	})
}
