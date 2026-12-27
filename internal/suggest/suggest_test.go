package suggest

import (
	"strings"
	"testing"
	"time"

	"screen-dvr/internal/blocks"
)

var (
	dvr  = Task{"p_dvr", "Desktop", "a_dev", "Entwicklung"}
	shop = Task{"p_shop", "Shop", "a_meet", "Besprechung"}
)

func at(day int, clock string) time.Time {
	t, err := time.Parse("2006-01-02 15:04", "2026-12-01 "+clock)
	if err != nil {
		panic(err)
	}
	return t.AddDate(0, 0, day-1)
}

type past struct {
	segs   []blocks.Segment
	booked []Booking
}

func (p *past) work(day int, from, to, process, title string) {
	p.segs = append(p.segs, blocks.Segment{Start: at(day, from), End: at(day, to), Process: process, Title: title})
}

func (p *past) book(day int, from, to string, t Task) {
	p.booked = append(p.booked, Booking{at(day, from), at(day, to), t})
}

// history: on five days the desktop in the morning, the shop in the afternoon,
// and videos that nobody books.
func history() *past {
	p := &past{}
	for day := 1; day <= 5; day++ {
		p.work(day, "09:00", "10:30", "Code.exe", "main.go - screen-dvr - Visual Studio Code")
		p.work(day, "10:30", "11:00", "chrome.exe", "Pull request 7 - Wails - GitHub - Google Chrome")
		p.book(day, "09:00", "11:00", dvr)
		p.work(day, "12:00", "12:40", "chrome.exe", "Katzenvideo - YouTube - Google Chrome")
		p.work(day, "13:00", "14:00", "chrome.exe", "Bestellungen - Musterladen Backoffice - Google Chrome")
		p.work(day, "14:00", "14:30", "olk.exe", "Rechnung Dezember - Outlook")
		p.book(day, "13:00", "14:30", shop)
	}
	return p
}

func guess(t *testing.T, p *past, around []Booking, windows ...[2]string) Suggestion {
	t.Helper()
	var segs []blocks.Segment
	for i, w := range windows {
		start := at(9, "09:00").Add(time.Duration(i) * 20 * time.Minute)
		segs = append(segs, blocks.Segment{Start: start, End: start.Add(20 * time.Minute), Process: w[0], Title: w[1]})
	}
	return Learn(p.segs, p.booked).Suggest(segs[0].Start, segs[len(segs)-1].End, segs, around)
}

func TestKnownWorkIsSure(t *testing.T) {
	got := guess(t, history(), nil, [2]string{"Code.exe", "other.go - screen-dvr - Visual Studio Code"})
	if got.Sure != High || got.Task != dvr {
		t.Errorf("%+v", got)
	}
	if want := "Ordner „screen-dvr“ (5 Buchungen)"; len(got.Reasons) != 1 || got.Reasons[0] != want {
		t.Errorf("%q", got.Reasons)
	}
}

func TestSignsOfSeveralWindowsAddUp(t *testing.T) {
	got := guess(t, history(), nil,
		[2]string{"chrome.exe", "Neue Bestellung 4711 - Musterladen Backoffice - Google Chrome"},
		[2]string{"olk.exe", "Rechnung Januar - Outlook"})
	if got.Sure != High || got.Task != shop {
		t.Errorf("%+v", got)
	}
	if all := strings.Join(got.Reasons, "; "); !strings.Contains(all, "„Musterladen Backoffice“ im Fenstertitel") || !strings.Contains(all, "Outlook") {
		t.Errorf("%s", all)
	}
}

func TestWhatNobodyBooksStaysUnclear(t *testing.T) {
	got := guess(t, history(), nil, [2]string{"chrome.exe", "Hundevideo - YouTube - Google Chrome"})
	if got.Sure != Unclear || got.ProjectID != "" || got.Reasons == nil {
		t.Errorf("%+v", got)
	}
}

func TestSeenOnceIsNotSure(t *testing.T) {
	p := &past{}
	p.work(1, "09:00", "11:00", "Code.exe", "main.go - screen-dvr - Visual Studio Code")
	p.book(1, "09:00", "11:00", dvr)
	if got := guess(t, p, nil, [2]string{"Code.exe", "main.go - screen-dvr - Visual Studio Code"}); got.Sure != Maybe || got.Task != dvr {
		t.Errorf("%+v", got)
	}
}

func TestSharedToolsDecideNothing(t *testing.T) {
	p := &past{}
	for day := 1; day <= 6; day++ {
		p.work(day, "09:00", "10:00", "slack.exe", "Slack")
		p.book(day, "09:00", "10:00", []Task{dvr, shop}[day%2])
	}
	if got := guess(t, p, nil, [2]string{"slack.exe", "Slack"}); got.Sure == High {
		t.Errorf("%+v", got)
	}
}

func TestNeighboursHelp(t *testing.T) {
	before := Booking{at(9, "08:00"), at(9, "08:55"), dvr}
	after := Booking{at(9, "09:20"), at(9, "10:00"), dvr}
	unknown := [2]string{"notepad.exe", "xyz"}
	if got := guess(t, history(), []Booking{before, after}, unknown); got.Sure != Maybe || got.ProjectID != "p_dvr" ||
		len(got.Reasons) != 1 || got.Reasons[0] != "davor und danach dasselbe Projekt" {
		t.Errorf("%+v", got)
	}
	if got := guess(t, history(), []Booking{before}, unknown); got.Sure != Unclear {
		t.Errorf("one neighbour is not enough: %+v", got)
	}
	far := Booking{at(9, "06:00"), at(9, "07:00"), dvr}
	if got := guess(t, history(), []Booking{far, after}, unknown); got.Sure != Unclear {
		t.Errorf("two hours before is no neighbour: %+v", got)
	}
}

func TestSigns(t *testing.T) {
	show := func(process, title string) string {
		var out []string
		for _, s := range Signs(process, title) {
			out = append(out, s.Show)
		}
		return strings.Join(out, " | ")
	}
	for _, c := range [][3]string{
		{"Code.exe", "a.go - screen-dvr - Visual Studio Code", "Ordner „screen-dvr“ | Programm VS Code"},
		{"chrome.exe", "Angebot 2026 - shop.example.com - Google Chrome", "Webseite „shop.example.com“ | „Angebot 2026“ im Fenstertitel | „shop.example.com“ im Fenstertitel | „Angebot“ im Fenstertitel | „shop“ im Fenstertitel | „example“ im Fenstertitel"},
		{"msedge.exe", "Lager und 3 weitere Seiten - Arbeit - Microsoft\u200b Edge", "„Lager“ im Fenstertitel | „Arbeit“ im Fenstertitel"},
		{"chrome.exe", "12:30 - Neue Seite - Google Chrome", "„Neue Seite“ im Fenstertitel"},
		{"", "", ""},
	} {
		if got := show(c[0], c[1]); got != c[2] {
			t.Errorf("%s:\ngot  %s\nwant %s", c[1], got, c[2])
		}
	}
}
