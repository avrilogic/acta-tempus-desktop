package suggest

import (
	"regexp"
	"strings"
	"unicode"

	"screen-dvr/internal/blocks"
)

// Sign is something in a window that may tell what the time was for.
type Sign struct {
	key string
	// Show names it for the person.
	Show string
}

// browsers put their name behind the title of the page. The program itself says
// nothing: everything happens in there.
var browsers = map[string]string{
	"chrome.exe": "Google Chrome", "msedge.exe": "Edge", "brave.exe": "Brave", "firefox.exe": "Mozilla Firefox",
	"opera.exe": "Opera", "vivaldi.exe": "Vivaldi", "arc.exe": "Arc", "zen.exe": "Zen Browser",
}

// between are the marks that titles are put together with.
var between = regexp.MustCompile(` [-–—|·•:/] |: | \| `)

// domain finds the address of a site in a title, as some pages and tools write
// it. The ending keeps file names such as main.go out.
var domain = regexp.MustCompile(`(?i)\b(?:[a-z0-9](?:[a-z0-9-]*[a-z0-9])?\.)+(?:com|org|net|de|at|ch|eu|io|dev|app|ai|info|cloud|shop|tv|local|test|mgmt)\b`)

// more is what Edge adds for its other tabs.
var more = regexp.MustCompile(` (?:und \d+ weitere Seiten?|and \d+ more pages?)`)

const (
	shortest, longest = 4, 60
	maxWords          = 12
)

// common words stand in titles of every kind.
var common = words(`aber alle alles auch beim dass dein deine deiner denn diese dieser dieses doch durch eine einem
	einen einer eines eure euch habe haben hier ihre ihren immer kein keine mein meine meiner mehr mich nach nicht noch
	oder ohne sein seine sich sind über unser unsere unter viel wann warum weil wenn werden wird wurde zwischen
	about after also been before from have here into just more only other over some than that their them then there
	these they this what when where which will with your
	neue neuer neues neuen datei ordner fenster seite seiten startseite home page file untitled unbenannt dokument
	google chrome microsoft edge brave firefox mozilla opera vivaldi browser visual studio code windows
	https http www html`)

func words(text string) map[string]bool {
	out := map[string]bool{}
	for _, w := range strings.Fields(text) {
		out[w] = true
	}
	return out
}

// Signs lists what a window shows, the most telling first: the folder in the
// editor, sites, the parts of the title, its words and the program.
func Signs(process, title string) []Sign {
	var out []Sign
	seen := map[string]bool{}
	add := func(kind, text, show string) {
		key := kind + "\x00" + strings.ToLower(text)
		if text != "" && !seen[key] {
			seen[key] = true
			out = append(out, Sign{key, show})
		}
	}
	program := strings.ToLower(process)
	name, browser := browsers[program]
	folder := blocks.Workspace(process, title)
	if folder != "" {
		// Files come and go; the folder is the work.
		add("folder", folder, "Ordner „"+folder+"“")
	} else {
		text := strings.Map(func(r rune) rune {
			if unicode.Is(unicode.Cf, r) {
				return -1 // Edge hides one in its name
			}
			return r
		}, title)
		if browser {
			if i := strings.LastIndex(text, name); i > 0 {
				text = strings.TrimRight(strings.TrimSuffix(text[:i], "Microsoft "), " -–—")
			}
			text = more.ReplaceAllString(text, "")
		}
		for _, d := range domain.FindAllString(text, -1) {
			d = strings.TrimPrefix(strings.ToLower(d), "www.")
			add("site", d, "Webseite „"+d+"“")
		}
		parts := between.Split(text, -1)
		for _, p := range parts {
			p = strings.TrimSpace(p)
			if n := len([]rune(p)); n >= shortest && n <= longest && !common[strings.ToLower(p)] && telling(p) {
				add("text", p, "„"+p+"“ im Fenstertitel")
			}
		}
		n := 0
		for _, w := range strings.FieldsFunc(text, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '-' && r != '_' }) {
			w = strings.Trim(w, "-_")
			if len([]rune(w)) < shortest || common[strings.ToLower(w)] || !telling(w) {
				continue
			}
			add("text", w, "„"+w+"“ im Fenstertitel")
			if n++; n == maxWords {
				break
			}
		}
	}
	if !browser && process != "" {
		add("program", program, "Programm "+blocks.ProgramName(process))
	}
	return out
}

// telling: a time or a number is another one tomorrow.
func telling(text string) bool {
	letters := 0
	for _, r := range text {
		if unicode.IsLetter(r) {
			letters++
		}
	}
	return letters >= shortest-1
}
