package api

import (
	"bytes"
	"fmt"
	"image"
	"image/jpeg"
	"maps"
	"net/http/httptest"
	"testing"
	"time"

	"screen-dvr/internal/acta/actatest"
	"screen-dvr/internal/db"
)

func TestPinGoesWithItsEntry(t *testing.T) {
	f := setup(t)
	f.keys.key = actatest.Key
	day, start := work(t, 9, "screen-dvr")
	var picture bytes.Buffer
	if err := jpeg.Encode(&picture, image.NewRGBA(image.Rect(0, 0, 200, 100)), nil); err != nil {
		t.Fatal(err)
	}
	session, _ := db.NewSession("s")
	if err := db.Insert(session, start.Add(time.Minute), "t", "Code.exe", 1, 200, 100, picture.Bytes()); err != nil {
		t.Fatal(err)
	}
	shots, _ := db.ShotsBetween(start, start.Add(time.Hour), "")

	// The second one reaches over the edge and is cut there.
	for _, cut := range []map[string]any{{}, {"x": 150, "y": 50, "w": 100, "h": 50}} {
		cut["shotId"] = shots[0].ID
		if code := f.call("POST", "/api/pins", cut, nil); code != 200 {
			t.Fatal(code)
		}
	}
	for _, bad := range []map[string]any{{"shotId": 99}, {"shotId": shots[0].ID, "x": 5}, {"shotId": shots[0].ID, "x": -1, "w": 50, "h": 50}} {
		if code := f.call("POST", "/api/pins", bad, nil); code != 400 {
			t.Errorf("%v: %d", bad, code)
		}
	}
	var pins []db.Pin
	f.call("GET", "/api/pins?day="+day, nil, &pins)
	if len(pins) != 2 || pins[0].At != start.Add(time.Minute).UnixMilli() {
		t.Fatalf("%+v", pins)
	}
	for i, want := range []image.Point{{X: 200, Y: 100}, {X: 50, Y: 50}} {
		w := httptest.NewRecorder()
		f.api.ServeHTTP(w, httptest.NewRequest("GET", fmt.Sprintf("/api/pins/%d/image", pins[i].ID), nil))
		if size, err := jpeg.DecodeConfig(w.Body); err != nil || size.Width != want.X || size.Height != want.Y {
			t.Errorf("picture %d: %+v, %v", i, size, err)
		}
	}

	var made struct{ ID string }
	f.call("POST", "/api/acta/entries", map[string]any{"requestId": "r", "projectId": "p_dvr",
		"start": start.UnixMilli(), "end": start.Add(time.Hour).UnixMilli()}, &made)
	upload := fmt.Sprintf("/api/pins/%d/upload", pins[1].ID)
	var refused struct{ Error string }
	if code := f.call("POST", upload, map[string]string{"entryId": "gone"}, &refused); code != 409 || refused.Error == "" {
		t.Errorf("unknown entry: %d %+v", code, refused)
	}
	if code := f.call("POST", upload, map[string]string{"entryId": made.ID}, nil); code != 200 || f.acta.Files[made.ID] != 1 {
		t.Errorf("upload: %d, %v", code, f.acta.Files)
	}
	if code := f.call("POST", upload, map[string]string{"entryId": made.ID}, nil); code != 400 || f.acta.Files[made.ID] != 1 {
		t.Errorf("second upload: %d, %v", code, f.acta.Files)
	}
	// A booking that is taken back frees its pictures for the next one.
	f.call("DELETE", "/api/acta/entries/"+made.ID, nil, nil)
	if f.call("GET", "/api/pins?day="+day, nil, &pins); pins[1].EntryID != "" {
		t.Errorf("after undo: %+v", pins)
	}
	// Without its picture a pin is nothing.
	f.call("POST", "/api/cleanup", map[string]any{"from": day, "to": day}, nil)
	if f.call("GET", "/api/pins?day="+day, nil, &pins); len(pins) != 0 {
		t.Errorf("after cleanup: %+v", pins)
	}
}

func TestPrograms(t *testing.T) {
	f := setup(t)
	work(t, 9, "x")
	if err := db.SaveIcon("code.exe", []byte("png")); err != nil {
		t.Fatal(err)
	}
	var list []program
	f.call("GET", "/api/programs", nil, &list)
	if len(list) != 1 || list[0] != (program{"Code.exe", "VS Code", 1, true}) {
		t.Errorf("%+v", list)
	}
	for path, want := range map[string]int{"Code.exe": 200, "other.exe": 404} {
		w := httptest.NewRecorder()
		f.api.ServeHTTP(w, httptest.NewRequest("GET", "/api/programs/icon?process="+path, nil))
		if w.Code != want {
			t.Errorf("icon of %s: %d", path, w.Code)
		}
	}
}

func TestColorsStayWithTheirProgram(t *testing.T) {
	names := func(s string) (out []string) {
		for _, r := range s {
			out = append(out, string(r))
		}
		return
	}
	for _, c := range []struct {
		old    map[string]int
		ranked string
		want   map[string]int
	}{
		{nil, "ab", map[string]int{"a": 1, "b": 2}},
		{map[string]int{"a": 1, "b": 2}, "cba", map[string]int{"a": 1, "b": 2, "c": 3}},
		// b is gone, c takes its place.
		{map[string]int{"a": 1, "b": 2}, "ac", map[string]int{"a": 1, "c": 2}},
		// x fell to place nine and keeps its color; h has to wait for one.
		{map[string]int{"x": 1}, "abcdefghx", map[string]int{"x": 1, "a": 2, "b": 3, "c": 4, "d": 5, "e": 6, "f": 7, "g": 8}},
	} {
		if got := assignColors(c.old, names(c.ranked)); !maps.Equal(got, c.want) {
			t.Errorf("%v, %s: %v, want %v", c.old, c.ranked, got, c.want)
		}
	}
}
