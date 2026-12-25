package webui

import (
	"net/http/httptest"
	"testing"
	"testing/fstest"
)

func TestPagesAndFiles(t *testing.T) {
	h := serve(fstest.MapFS{
		"index.html":  {Data: []byte("page")},
		"_app/x.js":   {Data: []byte("script")},
		"favicon.svg": {Data: []byte("<svg/>")},
	})
	for path, want := range map[string]struct {
		code int
		body string
	}{
		"/":                 {200, "page"},
		"/index.html":       {200, "page"},
		"/settings":         {200, "page"},
		"/_app":             {200, "page"},
		"/_app/x.js":        {200, "script"},
		"/_app/gone.js":     {404, "404 page not found\n"},
		"/../../etc/passwd": {200, "page"},
	} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != want.code || w.Body.String() != want.body {
			t.Errorf("%s: %d %q, want %d %q", path, w.Code, w.Body, want.code, want.body)
		}
	}
}
