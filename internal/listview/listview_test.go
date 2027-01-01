package listview

import (
	"strings"
	"testing"
	"time"

	"github.com/devinthemtn/katTasks/internal/dates"
	"github.com/devinthemtn/katTasks/internal/query"
	"github.com/devinthemtn/katTasks/internal/todo"
)

var now = time.Date(2026, 11, 18, 10, 0, 0, 0, time.Local)

func TestPrioritySortPutsOverdueFirst(t *testing.T) {
	hi := todo.Parse("(A) important due:2026-11-21")
	late := todo.Parse("(C) late due:2026-11-16")
	none := todo.Parse("(B) no date")
	if Compare("priority", late, hi, now) >= 0 {
		t.Error("overdue (C) should sort before (A) due later")
	}
	if Compare("priority", late, none, now) >= 0 {
		t.Error("overdue (C) should sort before undated (B)")
	}
	if Compare("priority", hi, none, now) >= 0 {
		t.Error("(A) should still sort before (B) when neither is overdue")
	}
	if Compare("priority", todo.Parse("today due:2026-11-18"), hi, now) <= 0 {
		t.Error("a task due today isn't overdue")
	}
}

func TestSidebarAndVisible(t *testing.T) {
	tasks := []*todo.Task{
		todo.Parse("(B) one +Work @phone"),
		todo.Parse("x done +Work"),
		todo.Parse("(A) two +Home due:2026-11-20"),
	}
	side, known := Sidebar(tasks, map[string]string{"urgent": "pri:A"}, false, now)
	var got []string
	for _, e := range side {
		got = append(got, e.Kind.String()+":"+e.Label())
	}
	want := []string{"all:All tasks", "due:Has due date", "header:SAVED", "saved:urgent",
		"header:PROJECTS", "project:+Home", "project:+Work", "header:CONTEXTS", "context:@phone"}
	if len(got) != len(want) {
		t.Fatalf("sidebar = %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("sidebar = %v, want %v", got, want)
		}
	}
	if side[0].Count != 2 || side[6].Count != 1 {
		t.Errorf("counts: all %d, +Work %d", side[0].Count, side[6].Count)
	}
	if known[0] != "+Work" {
		t.Errorf("known = %v, most used first", known)
	}
	if i := Find(side, Project, "+Work"); i != 6 {
		t.Errorf("Find = %d", i)
	}

	vis := Visible(tasks, side[6], query.Query{}, Hide{}, "priority", now)
	if len(vis) != 2 || vis[0] != tasks[0] {
		t.Errorf("visible +Work = %v", vis)
	}
	if q := CurrentQuery(side[6], "milk", nil); q != "+Work milk" {
		t.Errorf("CurrentQuery = %q", q)
	}
}

func TestSidebarNoProject(t *testing.T) {
	tasks := []*todo.Task{
		todo.Parse("one +Work"),
		todo.Parse("two @phone"),
		todo.Parse("x three"),
	}
	side, _ := Sidebar(tasks, nil, false, now)
	i := -1
	for j, e := range side {
		if e.Kind == NoProject {
			i = j
		}
	}
	if i < 0 || side[i-1].Kind != Project || side[i].Label() != "No project" || side[i].Count != 1 {
		t.Fatalf("sidebar = %v, want No project after the projects, count 1", side)
	}
	if side[i].Kind.String() != "noproject" {
		t.Errorf("String = %q", side[i].Kind.String())
	}
	vis := Visible(tasks, side[i], query.Query{}, Hide{}, "priority", now)
	if len(vis) != 2 || vis[0] != tasks[1] || vis[1] != tasks[2] {
		t.Errorf("visible = %v", vis)
	}
	if vis := Visible(tasks, side[i], query.Query{}, Hide{Done: true}, "priority", now); len(vis) != 1 {
		t.Errorf("visible, done hidden = %v", vis)
	}
	if q := CurrentQuery(side[i], "milk", nil); q != "project:none milk" {
		t.Errorf("CurrentQuery = %q", q)
	}
	if Find(side, NoProject, "") != i {
		t.Error("Find NoProject")
	}

	// Without any projects it would just repeat All tasks.
	side, _ = Sidebar(tasks[1:], nil, false, now)
	for _, e := range side {
		if e.Kind == NoProject {
			t.Errorf("sidebar without projects has No project: %v", side)
		}
	}
	// Every task has a project: nothing to show.
	side, _ = Sidebar(tasks[:1], nil, false, now)
	for _, e := range side {
		if e.Kind == NoProject {
			t.Errorf("sidebar has No project with none unfiled: %v", side)
		}
	}
}

func TestDueLabel(t *testing.T) {
	for _, c := range []struct {
		date, label string
		kind        DueKind
	}{
		{"2026-11-15", "overdue 3d", DueOverdue},
		{"2026-11-18", "today", DueToday},
		{"2026-11-19", "tomorrow", DueSoon},
		{"2026-11-21", "Sat", DueSoon},
		{"2026-12-24", "Dec 24", DueLater},
		{"2027-01-02", "2027-01-02", DueLater},
	} {
		d, _ := time.ParseInLocation(todo.DateLayout, c.date, time.Local)
		if l, k := DueLabel(d, now, dates.Format{}); l != c.label || k != c.kind {
			t.Errorf("DueLabel(%s) = %q %s, want %q %s", c.date, l, k, c.label, c.kind)
		}
	}
}

func TestIsTagSkipsTimes(t *testing.T) {
	for w, want := range map[string]bool{"due:2026-11-18": true, "at:9:30": true, "14:30": false, "9:05pm": false, "http://x": false} {
		if got := IsTag(w); got != want {
			t.Errorf("IsTag(%q) = %v", w, got)
		}
	}
}

func TestSidebarOrderIsStableForCaseOnlyDifferences(t *testing.T) {
	now := time.Date(2026, 11, 18, 9, 0, 0, 0, time.Local)
	tasks := []*todo.Task{
		todo.Parse("a +work"), todo.Parse("b +Work"), todo.Parse("c +WORK"), todo.Parse("d +home"),
	}
	want := []string{"+home", "+WORK", "+Work", "+work"}
	for range 50 {
		side, _ := Sidebar(tasks, nil, false, now)
		var got []string
		for _, e := range side {
			if e.Kind == Project {
				got = append(got, e.Value)
			}
		}
		if strings.Join(got, ",") != strings.Join(want, ",") {
			t.Fatalf("projects = %v, want %v", got, want)
		}
	}
}

func TestHideFuture(t *testing.T) {
	now := time.Date(2026, 11, 20, 12, 0, 0, 0, time.Local)
	tasks := []*todo.Task{todo.Parse("Now +A"), todo.Parse("Later +B @c t:2026-12-01")}
	side, known := Sidebar(tasks, map[string]string{"later": "t:future", "b": "+B"}, true, now)
	if len(known) != 3 {
		t.Errorf("known %v", known)
	}
	want := map[string]int{"": 1, "later": 1, "b": 0, "+A": 1, "+B": 0, "@c": 0}
	for _, e := range side {
		if e.Kind == All || e.Kind == Saved || e.Kind == Project || e.Kind == Context {
			if e.Count != want[e.Value] {
				t.Errorf("%q counts %d, want %d", e.Value, e.Count, want[e.Value])
			}
			if n := len(Visible(tasks, e, query.Query{}, Hide{Future: true}, "file", now)); n != e.Count {
				t.Errorf("%q shows %d but counts %d", e.Value, n, e.Count)
			}
		}
	}
}
