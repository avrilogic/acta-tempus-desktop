package acta

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// server answers every call with one status, type and body and keeps the last
// request.
func server(t *testing.T, status int, contentType, body string) (*Client, *struct {
	header http.Header
	path   string
	args   map[string]any
	tool   string
}) {
	t.Helper()
	got := &struct {
		header http.Header
		path   string
		args   map[string]any
		tool   string
	}{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Params struct {
				Name      string         `json:"name"`
				Arguments map[string]any `json:"arguments"`
			} `json:"params"`
		}
		data, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(data, &req)
		got.header, got.path, got.args, got.tool = r.Header, r.URL.Path, req.Params.Arguments, req.Params.Name
		w.Header().Set("Content-Type", contentType)
		if status == http.StatusFound {
			w.Header().Set("Location", "https://example.com/mcp")
		}
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(srv.Close)
	c, err := New(srv.URL+"/", "atk_test", "1.2.3")
	if err != nil {
		t.Fatal(err)
	}
	return c, got
}

func result(structured string, isError bool) string {
	e := "false"
	if isError {
		e = "true"
	}
	return `{"jsonrpc":"2.0","id":1,"result":{"content":[{"type":"text","text":"Text der Antwort"}],"structuredContent":` +
		structured + `,"isError":` + e + `}}`
}

func TestBook(t *testing.T) {
	c, got := server(t, 200, "application/json", result(`{"ok":true,"operationId":"op_1","entry":{"id":"e1",
		"start":"2026-12-25T09:00:00+01:00","end":"2026-12-25T10:00:00+01:00","projectId":"p1","project":"DVR","customer":null,"activity":null}}`, false))
	zone := time.FixedZone("CET", 3600)
	b, err := c.Book(context.Background(), NewEntry{
		RequestID: "r1", ProjectID: "p1", Description: "Umbau",
		Start: time.Date(2026, 12, 25, 9, 0, 0, 0, zone), End: time.Date(2026, 12, 25, 10, 0, 0, 0, zone),
	})
	if err != nil || b.OperationID != "op_1" || b.Entry.ID != "e1" || b.Entry.End.Sub(b.Entry.Start) != time.Hour {
		t.Fatalf("%+v, %v", b, err)
	}
	if got.path != "/mcp" || got.tool != "create_entry" || got.args["start"] != "2026-12-25T09:00:00+01:00" ||
		got.args["requestId"] != "r1" {
		t.Errorf("request %+v", got)
	}
	if _, has := got.args["activityId"]; has {
		t.Error("an empty activity must not be sent")
	}
	if got.header.Get("Authorization") != "Bearer atk_test" || got.header.Get("User-Agent") != "ActaTempusDesktop/1.2.3" {
		t.Errorf("header %v", got.header)
	}
}

func TestRefusalIsItsOwnError(t *testing.T) {
	c, _ := server(t, 200, "application/json", result(`{"ok":false,"reason":"overlap","message":"Überschneidet sich."}`, false))
	_, err := c.Book(context.Background(), NewEntry{})
	var r *Refusal
	if !errors.As(err, &r) || r.Reason != "overlap" || r.Message != "Überschneidet sich." {
		t.Errorf("err = %#v", err)
	}
}

func TestEventStreamAnswer(t *testing.T) {
	c, _ := server(t, 200, "text/event-stream",
		"event: message\ndata: "+strings.ReplaceAll(result(`{"projects":[{"id":"p1","title":"DVR","customer":"Jean"}],"activities":[]}`, false), "\n", "")+"\n\n")
	cat, err := c.Catalog(context.Background())
	if err != nil || len(cat.Projects) != 1 || *cat.Projects[0].Customer != "Jean" {
		t.Errorf("%+v, %v", cat, err)
	}
}

func TestErrorsSayWhatToDo(t *testing.T) {
	for _, c := range []struct {
		status int
		body   string
		want   string
	}{
		{401, `{}`, "API-Schlüssel"},
		{404, `Not Found`, "MCP-Dienst"},
		{429, `{}`, "Zu viele"},
		{302, ``, "HTTP 302"},
		{200, `<html>`, "kein ActaTempus"},
		{200, `{"error":{"code":-32602,"message":"Tool create_entry not found"}}`, "darf das nicht"},
		{200, result(`null`, true), "Text der Antwort"},
	} {
		client, _ := server(t, c.status, "application/json", c.body)
		_, err := client.WhoAmI(context.Background())
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%d %s: err = %v, want %q", c.status, c.body, err, c.want)
		}
	}
}

func TestAddress(t *testing.T) {
	for in, want := range map[string]string{
		"https://a.example":        "https://a.example/mcp",
		"https://a.example/mcp":    "https://a.example/mcp",
		"https://a.example/x/":     "https://a.example/x/mcp",
		"http://localhost:5173":    "http://localhost:5173/mcp",
		"http://a.example":         "",
		"a.example":                "",
		"http://127.0.0.1.nip.io/": "",
	} {
		c, err := New(in, "k", "1")
		if (err != nil) != (want == "") || (c != nil && c.endpoint != want) {
			t.Errorf("New(%q) = %+v, %v", in, c, err)
		}
	}
	if _, err := New("https://a.example", " ", "1"); !errors.Is(err, ErrNoKey) {
		t.Errorf("err = %v", err)
	}
}

func TestAttach(t *testing.T) {
	c, got := server(t, 200, "application/json", `{"success":true}`)
	if err := c.Attach(context.Background(), "e 1", "Bildschirm ü.jpg", []byte("jpeg")); err != nil {
		t.Fatal(err)
	}
	if got.path != "/mcp/entries/e 1/documents" || got.header.Get("Authorization") != "Bearer atk_test" ||
		!strings.HasPrefix(got.header.Get("Content-Type"), "multipart/form-data") {
		t.Errorf("request %+v", got)
	}
	for _, c := range []struct {
		status int
		body   string
		want   string
	}{
		{404, `Not found`, "neuere Version"},
		{405, `<html>`, "neuere Version"},
		{404, `{"error":"not_found","message":"Kein Eintrag."}`, "Kein Eintrag."},
		{401, `{"error":"unauthorized","message":"Sign in"}`, "API-Schlüssel"},
	} {
		client, _ := server(t, c.status, "application/json", c.body)
		err := client.Attach(context.Background(), "e1", "a.jpg", nil)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%d %s: err = %v, want %q", c.status, c.body, err, c.want)
		}
	}
}
