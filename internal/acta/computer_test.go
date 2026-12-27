package acta

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestABusyDayFits(t *testing.T) {
	a := DayAnswer{ID: "q"}
	for i := range maxDayBlocks + 5 {
		b := DayBlock{Topic: "t", Minutes: 10 + i}
		for range maxDayWindows + 3 {
			b.Windows = append(b.Windows, DayWindow{Program: "P", Title: strings.Repeat("ä", 400), Minutes: 1})
		}
		a.Blocks = append(a.Blocks, b)
	}
	body, err := a.encode()
	if err != nil || len(body) > maxDayBytes {
		t.Fatalf("%d bytes, %v", len(body), err)
	}
	var got DayAnswer
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatal(err)
	}
	// The five shortest are gone, and every block lost the same windows.
	if len(got.Blocks) != maxDayBlocks || got.Blocks[0].Minutes != 15 || len(got.Blocks[0].Windows) != 1 ||
		len([]rune(got.Blocks[0].Windows[0].Title)) != maxDayText {
		t.Errorf("%d blocks, first %+v", len(got.Blocks), got.Blocks[0])
	}
	if len(a.Blocks[0].Windows) != maxDayWindows+3 {
		t.Error("the day itself was cut")
	}
	// Even texts without an end fit.
	for i := range a.Blocks {
		a.Blocks[i].Topic, a.Blocks[i].Project, a.Blocks[i].Description = strings.Repeat("😀", 400), strings.Repeat("😀", 400), strings.Repeat("😀", 400)
	}
	if body, err := a.encode(); err != nil || len(body) > maxDayBytes || !strings.Contains(string(body), "blocks") {
		t.Errorf("%d bytes, %v", len(body), err)
	}
}

func TestQuestionRefusals(t *testing.T) {
	for _, c := range []struct {
		status int
		header string
		body   string
		is     func(error) bool
	}{
		{401, "", "", func(err error) bool { return errors.Is(err, ErrKeyRefused) }},
		{404, "", "", func(err error) bool { return errors.Is(err, ErrNoQuestions) }},
		{405, "", "", func(err error) bool { return errors.Is(err, ErrNoQuestions) }},
		{429, "30", "", func(err error) bool { return later(err) == 30*time.Second }},
		{429, "soon", "", func(err error) bool { return later(err) == 0 }},
		{503, "", "", func(err error) bool { return err != nil }},
		{200, "", "<html>", func(err error) bool { return err != nil }},
		{204, "", "", func(err error) bool { return err == nil }},
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Retry-After", c.header)
			w.WriteHeader(c.status)
			_, _ = w.Write([]byte(c.body))
		}))
		client, err := New(srv.URL, "atk_x", "test")
		if err != nil {
			t.Fatal(err)
		}
		if q, err := client.NextQuestion(context.Background()); q != nil || !c.is(err) {
			t.Errorf("%d %q: %v, %v", c.status, c.header, q, err)
		}
		srv.Close()
	}
}

// later is the pause that an error asks for, or -1.
func later(err error) time.Duration {
	var l *Later
	if !errors.As(err, &l) {
		return -1
	}
	return l.Pause
}
