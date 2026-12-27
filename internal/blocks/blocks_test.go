package blocks

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

var day = time.Date(2026, 12, 25, 0, 0, 0, 0, time.UTC)

func clock(s string) time.Time {
	t, err := time.Parse("15:04:05", (s + ":00")[:8])
	if err != nil {
		panic(err)
	}
	return day.Add(t.Sub(time.Date(0, 1, 1, 0, 0, 0, 0, time.UTC)))
}

func seg(from, to, process, title string) Segment {
	return Segment{clock(from), clock(to), process, title}
}

func code(from, to, folder string) Segment {
	return seg(from, to, "Code.exe", "main.go - "+folder+" - Visual Studio Code")
}

var opt = Options{Gap: 5 * time.Minute, Min: 5 * time.Minute}

func show(bs []Block) string {
	var out []string
	for _, b := range bs {
		out = append(out, fmt.Sprintf("%s-%s %s", b.Start.Format("15:04"), b.End.Format("15:04"), b.Topic))
	}
	return strings.Join(out, " | ")
}

func check(t *testing.T, got []Block, want string) {
	t.Helper()
	if s := show(got); s != want {
		t.Errorf("got  %s\nwant %s", s, want)
	}
}

func TestBrowserBelongsToTheWorkAroundIt(t *testing.T) {
	check(t, Build([]Segment{
		seg("09:10", "09:14", "brave.exe", "Docs"),
		code("09:14", "09:50", "screen-dvr"),
		seg("09:50", "10:00", "brave.exe", "Wails"),
		code("10:00", "10:45", "screen-dvr"),
	}, nil, nil, opt), "09:10-10:45 screen-dvr")
}

func TestLongBrowsingAndPausesSplit(t *testing.T) {
	check(t, Build([]Segment{
		code("09:00", "10:00", "edgegate"),
		seg("10:00", "10:40", "brave.exe", "Video"),
		code("10:40", "11:00", "edgegate"),
		code("11:30", "12:00", "edgegate"),
	}, nil, nil, opt), "09:00-10:00 edgegate | 10:00-10:40 Brave | 10:40-11:00 edgegate | 11:30-12:00 edgegate")
}

func TestShortDetourJoinsItsNeighbour(t *testing.T) {
	check(t, Build([]Segment{
		code("09:00", "10:00", "edgegate"),
		code("10:00", "10:02", "postgate"),
		code("10:02", "10:30", "edgegate"),
		code("10:30", "11:00", "postgate"),
	}, nil, nil, opt), "09:00-10:30 edgegate | 10:30-11:00 postgate")
}

func TestRuleGivesTheProject(t *testing.T) {
	rules := []Rule{
		{ID: 1, Field: "process", Pattern: "brave", ProjectID: "p1", Project: "Recherche"},
		{ID: 2, Field: "title", Pattern: "Screen-DVR", ProjectID: "p2", Project: "DVR"},
	}
	got := Build([]Segment{
		code("09:00", "09:30", "screen-dvr"),
		seg("09:30", "09:40", "brave.exe", "jean/screen-dvr"),
		seg("09:40", "10:10", "brave.exe", "Nachrichten"),
	}, rules, nil, opt)
	check(t, got, "09:00-09:40 DVR | 09:40-10:10 Recherche")
	if got[0].Rule == nil || got[0].Rule.ID != 2 {
		t.Errorf("rule = %+v", got[0].Rule)
	}
}

func TestExceptionsAndRulesThatGoFirst(t *testing.T) {
	rules := []Rule{
		{ID: 1, Field: "title", Pattern: "musterladen", ProjectID: "p1", Unless: "Privatbestellung"},
		{ID: 2, Field: "title", Pattern: "musterladen backoffice", ProjectID: "p2"},
		{ID: 3, Field: "process", Pattern: "signal", Private: true, First: true},
	}
	for _, c := range []struct {
		process, title string
		want           int64
	}{
		{"brave.exe", "Musterladen", 1},
		{"brave.exe", "Musterladen Backoffice", 2},
		{"brave.exe", "Musterladen privatbestellung", 0},
		{"Signal.exe", "Musterladen Backoffice", 3},
	} {
		var got int64
		if r := Match(c.process, c.title, rules); r != nil {
			got = r.ID
		}
		if got != c.want {
			t.Errorf("%s: rule %d, want %d", c.title, got, c.want)
		}
	}
}

func TestNothingDisappearsIntoPrivateTime(t *testing.T) {
	rules := []Rule{{ID: 1, Field: "title", Pattern: "bank", Private: true}}
	got := Build([]Segment{
		seg("09:00", "09:20", "brave.exe", "Meine Bank"),
		seg("09:20", "09:30", "WindowsTerminal.exe", "make"),
		code("09:30", "10:00", "edgegate"),
	}, rules, nil, opt)
	check(t, got, "09:00-09:20 Privat | 09:20-10:00 edgegate")
	got = Build([]Segment{
		seg("09:00", "09:20", "brave.exe", "Meine Bank"),
		seg("09:20", "09:30", "WindowsTerminal.exe", "make"),
	}, rules, nil, opt)
	check(t, got, "09:00-09:20 Privat | 09:20-09:30 Terminal")
}

func TestNeverOverBookedTime(t *testing.T) {
	booked := []Interval{{clock("09:30:20"), clock("09:32:40")}, {clock("08:00"), clock("09:05")}}
	got := Build([]Segment{code("09:00", "10:00", "a")}, nil, booked, opt)
	check(t, got, "09:05-09:30 a | 09:33-10:00 a")
	for _, b := range got {
		for _, i := range booked {
			if b.Start.Before(i.End) && b.End.After(i.Start) {
				t.Errorf("%v–%v overlaps %v–%v", b.Start, b.End, i.Start, i.End)
			}
		}
	}
}

func TestNeverInTheFuture(t *testing.T) {
	o := opt
	o.Now = clock("09:29:50")
	check(t, Build([]Segment{code("09:00", "09:29:50", "a")}, nil, nil, o), "09:00-09:29 a")
	if got := Build([]Segment{code("09:00", "09:00:40", "a")}, nil, nil, opt); len(got) != 1 || got[0].End.Sub(got[0].Start) < time.Minute {
		t.Errorf("40 s rounds to a minute, got %s", show(got))
	}
	if got := Build([]Segment{code("09:00:10", "09:00:25", "a")}, nil, nil, opt); len(got) != 0 {
		t.Errorf("15 s is no block, got %s", show(got))
	}
}

func TestWorkspace(t *testing.T) {
	for _, c := range [][3]string{
		{"Code.exe", "main.go - screen-dvr - Visual Studio Code", "screen-dvr"},
		{"Code.exe", "screen-dvr - Visual Studio Code", "screen-dvr"},
		{"Code.exe", "a - b.txt - screen-dvr [WSL: Ubuntu] - Visual Studio Code", "screen-dvr"},
		{"Code.exe", "Visual Studio Code", ""},
		{"Code.exe", "notes.txt - Visual Studio Code", ""},
		{"Cursor.exe", "main.go - edgegate - Cursor", "edgegate"},
		{"goland64.exe", "edgegate – main.go", "edgegate"},
		{"brave.exe", "a - b - Brave", ""},
	} {
		if got := Workspace(c[0], c[1]); got != c[2] {
			t.Errorf("Workspace(%q) = %q, want %q", c[1], got, c[2])
		}
	}
}
