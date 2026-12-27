package signin

import (
	"bytes"
	"crypto/rand"
	_ "embed"
	"html/template"
	"net/http"

	"screen-dvr/assets"
)

//go:embed page.html
var pageHTML string

var page = template.Must(template.New("page").Parse(pageHTML))

// view is what a page in the browser says. It shows every text as text.
type view struct {
	Title, Text, More string

	Logo  template.HTML
	Nonce string
}

// protect keeps an answer out of every cache and its address out of the next
// request.
func protect(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Content-Type-Options", "nosniff")
}

func render(w http.ResponseWriter, status int, v view) {
	v.Logo, v.Nonce = template.HTML(assets.Logo), rand.Text()
	var body bytes.Buffer
	if err := page.Execute(&body, v); err != nil {
		http.Error(w, v.Title, http.StatusInternalServerError)
		return
	}
	protect(w)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy",
		"default-src 'none'; style-src 'nonce-"+v.Nonce+"'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
	w.WriteHeader(status)
	_, _ = w.Write(body.Bytes())
}
