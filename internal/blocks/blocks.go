// Package blocks sums up a day of window segments into the few stretches of
// work a person would book: "09:10–10:45, screen-dvr". It knows nothing about
// the database or ActaTempus.
package blocks

import (
	"sort"
	"strings"
	"time"
)

// Segment is one window in front, from Start until End.
type Segment struct {
	Start, End time.Time
	Process    string
	Title      string
}

// Interval is time that is already booked.
type Interval struct{ Start, End time.Time }

// Rule gives a project to every segment whose title or program contains
// Pattern, whatever the case.
type Rule struct {
	ID          int64  `json:"id"`
	Field       string `json:"field"` // "title" or "process"
	Pattern     string `json:"pattern"`
	ProjectID   string `json:"projectId"`
	Project     string `json:"project"`
	ActivityID  string `json:"activityId"`
	Description string `json:"description"`
	// Private: the time is nobody's business. It gets no project, and no agent
	// hears of it.
	Private bool `json:"private"`
	// Unless is an exception: the rule does not count for a title with this.
	Unless string `json:"unless"`
	// First: it goes before the other rules, whatever they look for.
	First bool `json:"first"`
}

// Options of Build.
type Options struct {
	Gap time.Duration // a pause this long ends a block
	Min time.Duration // a shorter block joins its neighbour
	Now time.Time     // no block ends later
}

// Part is one program and window title inside a block.
type Part struct {
	Process string
	Title   string
	Seconds int
}

// Block is a stretch of work.
type Block struct {
	Start, End time.Time
	// Rule is the rule that gave the project, or nil.
	Rule *Rule
	// Topic names the block without a rule: the folder open in the editor, or
	// the program that was in front the longest.
	Topic string
	// Strong is true when Topic is a folder or project name.
	Strong bool
	// Active is the time with a window in front, without short pauses.
	Active time.Duration
	Parts  []Part
}

// weakLimit: time without a topic of its own (a browser, a chat) belongs to
// the work around it, unless it goes on for this long.
const weakLimit = 15 * time.Minute

const maxParts = 8

// Build sums up segments, which may be in any order, around the booked
// intervals.
func Build(segments []Segment, rules []Rule, booked []Interval, opt Options) []Block {
	segs := clean(segments)
	var out []Block
	for _, free := range freeWindows(segs, booked) {
		for _, session := range sessions(clip(segs, free), opt.Gap) {
			out = append(out, build(session, rules, free, opt)...)
		}
	}
	return out
}

// clean sorts, drops empty segments and cuts overlaps.
func clean(in []Segment) []Segment {
	segs := make([]Segment, 0, len(in))
	for _, s := range in {
		if s.End.After(s.Start) {
			segs = append(segs, s)
		}
	}
	sort.SliceStable(segs, func(i, j int) bool { return segs[i].Start.Before(segs[j].Start) })
	out := segs[:0]
	var reach time.Time
	for _, s := range segs {
		if s.Start.Before(reach) {
			s.Start = reach
		}
		if !s.End.After(s.Start) {
			continue
		}
		reach = s.End
		out = append(out, s)
	}
	return out
}

// freeWindows are the stretches of the day that are not booked.
func freeWindows(segs []Segment, booked []Interval) []Interval {
	if len(segs) == 0 {
		return nil
	}
	busy := append([]Interval(nil), booked...)
	sort.Slice(busy, func(i, j int) bool { return busy[i].Start.Before(busy[j].Start) })
	// A minute of room on both ends, for rounding.
	from, to := segs[0].Start.Add(-time.Minute), segs[len(segs)-1].End.Add(time.Minute)
	var out []Interval
	for _, b := range busy {
		if b.Start.After(from) {
			out = append(out, Interval{from, minTime(b.Start, to)})
		}
		if b.End.After(from) {
			from = b.End
		}
		if !from.Before(to) {
			return out
		}
	}
	return append(out, Interval{from, to})
}

func clip(segs []Segment, w Interval) []Segment {
	var out []Segment
	for _, s := range segs {
		if s.Start.Before(w.Start) {
			s.Start = w.Start
		}
		if s.End.After(w.End) {
			s.End = w.End
		}
		if s.End.After(s.Start) {
			out = append(out, s)
		}
	}
	return out
}

func sessions(segs []Segment, gap time.Duration) [][]Segment {
	var out [][]Segment
	for i, s := range segs {
		if i == 0 || s.Start.Sub(segs[i-1].End) >= gap {
			out = append(out, nil)
		}
		out[len(out)-1] = append(out[len(out)-1], s)
	}
	return out
}

// label says what a segment belongs to. An empty key means: to the work
// around it.
type label struct {
	key    string
	rule   *Rule
	topic  string
	strong bool
}

type run struct {
	segs  []Segment
	times map[string]time.Duration
	lab   map[string]label
}

func (r *run) add(s Segment, l label) {
	if r.times == nil {
		r.times, r.lab = map[string]time.Duration{}, map[string]label{}
	}
	r.segs = append(r.segs, s)
	r.times[l.key] += s.End.Sub(s.Start)
	r.lab[l.key] = l
}

// main is the label with the most time; one with a key wins over none.
func (r *run) main() label {
	var best label
	var most time.Duration = -1
	keys := make([]string, 0, len(r.times))
	for k := range r.times {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if k != "" && r.times[k] > most {
			best, most = r.lab[k], r.times[k]
		}
	}
	return best
}

func (r *run) length() time.Duration {
	return r.segs[len(r.segs)-1].End.Sub(r.segs[0].Start)
}

func join(a, b *run) *run {
	out := &run{segs: append(append([]Segment(nil), a.segs...), b.segs...),
		times: map[string]time.Duration{}, lab: map[string]label{}}
	for _, r := range []*run{a, b} {
		for k, d := range r.times {
			out.times[k] += d
			out.lab[k] = r.lab[k]
		}
	}
	return out
}

func build(session []Segment, rules []Rule, free Interval, opt Options) []Block {
	var runs []*run
	last := "\x00"
	for _, s := range session {
		l := labelOf(s, rules)
		if l.key != last {
			runs = append(runs, &run{})
			last = l.key
		}
		runs[len(runs)-1].add(s, l)
	}
	runs = absorbWeak(runs)
	runs = mergeSame(runs)
	runs = absorbShort(runs, opt.Min)

	var out []Block
	for i, r := range runs {
		start, end := r.segs[0].Start, r.segs[len(r.segs)-1].End
		if i+1 < len(runs) {
			end = runs[i+1].segs[0].Start // no holes inside a session
		}
		start, end = start.Round(time.Minute), end.Round(time.Minute)
		if start.Before(free.Start) {
			start = free.Start
		}
		if end.After(free.End) {
			end = free.End
		}
		if !opt.Now.IsZero() && end.After(opt.Now) {
			end = opt.Now.Truncate(time.Minute)
		}
		if end.Sub(start) < time.Minute {
			continue
		}
		b := Block{Start: start, End: end}
		b.Parts, b.Active = parts(r.segs)
		l := r.main()
		b.Rule, b.Topic, b.Strong = l.rule, l.topic, l.strong
		if b.Topic == "" {
			b.Topic = mainProgram(r.segs)
		}
		out = append(out, b)
	}
	return out
}

// absorbWeak gives time without a label to the run before it, at the start to
// the run after it. A long stretch stays a block of its own, and nothing
// disappears into private time.
func absorbWeak(runs []*run) []*run {
	weak := func(r *run) bool { return r.main().key == "" && r.length() < weakLimit }
	takes := func(r *run) bool { l := r.main(); return l.rule == nil || !l.rule.Private }
	var out []*run
	for i := 0; i < len(runs); i++ {
		r := runs[i]
		switch {
		case weak(r) && len(out) > 0 && takes(out[len(out)-1]):
			out[len(out)-1] = join(out[len(out)-1], r)
		case weak(r) && i+1 < len(runs) && takes(runs[i+1]):
			runs[i+1] = join(r, runs[i+1])
		default:
			out = append(out, r)
		}
	}
	return out
}

func mergeSame(runs []*run) []*run {
	var out []*run
	for _, r := range runs {
		if n := len(out); n > 0 && out[n-1].main().key == r.main().key {
			out[n-1] = join(out[n-1], r)
			continue
		}
		out = append(out, r)
	}
	return out
}

// absorbShort joins the shortest run below limit to its longer neighbour until
// none is left.
func absorbShort(runs []*run, limit time.Duration) []*run {
	for len(runs) > 1 {
		short := -1
		for i, r := range runs {
			if r.length() < limit && (short < 0 || r.length() < runs[short].length()) {
				short = i
			}
		}
		if short < 0 {
			break
		}
		left := short - 1
		if short == 0 || (short+1 < len(runs) && runs[short+1].length() > runs[short-1].length()) {
			left = short
		}
		joined := join(runs[left], runs[left+1])
		runs = append(append(append([]*run(nil), runs[:left]...), joined), runs[left+2:]...)
		runs = mergeSame(runs)
	}
	return runs
}

func parts(segs []Segment) ([]Part, time.Duration) {
	type key struct{ p, t string }
	sum := map[key]time.Duration{}
	var active time.Duration
	for _, s := range segs {
		d := s.End.Sub(s.Start)
		sum[key{s.Process, s.Title}] += d
		active += d
	}
	out := make([]Part, 0, len(sum))
	for k, d := range sum {
		out = append(out, Part{k.p, k.t, int(d.Round(time.Second).Seconds())})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Seconds != out[j].Seconds {
			return out[i].Seconds > out[j].Seconds
		}
		return out[i].Process+out[i].Title < out[j].Process+out[j].Title
	})
	if len(out) > maxParts {
		out = out[:maxParts]
	}
	return out, active
}

func mainProgram(segs []Segment) string {
	sum := map[string]time.Duration{}
	best := ""
	for _, s := range segs {
		p := ProgramName(s.Process)
		sum[p] += s.End.Sub(s.Start)
		if best == "" || sum[p] > sum[best] {
			best = p
		}
	}
	return best
}

func labelOf(s Segment, rules []Rule) label {
	if r := Match(s.Process, s.Title, rules); r != nil {
		topic := r.Project
		if r.Private {
			topic = "Privat"
		}
		return label{key: "r\x00" + r.ProjectID + "\x00" + r.ActivityID, rule: r, topic: topic, strong: true}
	}
	if topic := Workspace(s.Process, s.Title); topic != "" {
		return label{key: "t\x00" + strings.ToLower(topic), topic: topic, strong: true}
	}
	return label{}
}

// Match returns the rule for a window: one that goes first, then a title rule
// before a program rule, then the longest pattern.
func Match(process, title string, rules []Rule) *Rule {
	title, process = strings.ToLower(title), strings.ToLower(process)
	var best *Rule
	for i := range rules {
		r := &rules[i]
		p := strings.ToLower(strings.TrimSpace(r.Pattern))
		if p == "" {
			continue
		}
		text := title
		if r.Field == "process" {
			text = process
		}
		if !strings.Contains(text, p) {
			continue
		}
		if not := strings.ToLower(strings.TrimSpace(r.Unless)); not != "" && strings.Contains(title, not) {
			continue
		}
		if best == nil || r.before(best) {
			best = r
		}
	}
	return best
}

func (r *Rule) before(other *Rule) bool {
	if r.First != other.First {
		return r.First
	}
	if r.Field != other.Field {
		return other.Field == "process"
	}
	return len(r.Pattern) > len(other.Pattern)
}

// editors show "file - folder - Editor"; the folder is what is worked on.
var editors = map[string]string{
	"code.exe":            "Visual Studio Code",
	"code - insiders.exe": "Visual Studio Code - Insiders",
	"vscodium.exe":        "VSCodium",
	"cursor.exe":          "Cursor",
	"windsurf.exe":        "Windsurf",
	"antigravity.exe":     "Antigravity",
	"zed.exe":             "Zed",
}

// jetbrains show "folder – file".
var jetbrains = map[string]bool{
	"idea64.exe": true, "goland64.exe": true, "pycharm64.exe": true, "webstorm64.exe": true,
	"clion64.exe": true, "rider64.exe": true, "rustrover64.exe": true, "phpstorm64.exe": true,
	"studio64.exe": true, "datagrip64.exe": true,
}

// Workspace returns the folder open in a code editor, or "".
func Workspace(process, title string) string {
	p := strings.ToLower(process)
	if jetbrains[p] {
		folder, _, _ := strings.Cut(title, " – ")
		folder, _, _ = strings.Cut(folder, " [")
		return strings.TrimSpace(folder)
	}
	name, ok := editors[p]
	if !ok {
		return ""
	}
	if i := strings.LastIndex(title, " - "+name); i >= 0 {
		title = title[:i]
	}
	fields := strings.Split(title, " - ")
	folder := strings.TrimSpace(fields[len(fields)-1])
	if len(fields) == 1 && (folder == name || strings.Contains(folder, ".")) {
		return "" // the welcome page, or a single file without a folder
	}
	// "screen-dvr [WSL: Ubuntu]", "screen-dvr (Workspace)"
	folder, _, _ = strings.Cut(folder, " [")
	folder = strings.TrimSuffix(folder, " (Workspace)")
	return strings.TrimSpace(folder)
}

// programs with a file name nobody knows them by.
var programs = map[string]string{
	"code.exe": "VS Code", "msedge.exe": "Edge", "chrome.exe": "Chrome", "brave.exe": "Brave",
	"firefox.exe": "Firefox", "explorer.exe": "Explorer", "windowsterminal.exe": "Terminal",
	"olk.exe": "Outlook", "outlook.exe": "Outlook", "ms-teams.exe": "Teams", "winword.exe": "Word",
	"excel.exe": "Excel", "powerpnt.exe": "PowerPoint", "applicationframehost.exe": "Windows-App",
	"claude.exe": "Claude", "screendvr.exe": "ActaTempus Desktop", "actatempusdvr.exe": "ActaTempus Desktop",
}

// ProgramName is the name to show for an exe.
func ProgramName(process string) string {
	if process == "" {
		return "Unbekannt"
	}
	if n, ok := programs[strings.ToLower(process)]; ok {
		return n
	}
	if i := len(process) - 4; i > 0 && strings.EqualFold(process[i:], ".exe") {
		return process[:i]
	}
	return process
}

func minTime(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}
