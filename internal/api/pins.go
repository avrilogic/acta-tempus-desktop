package api

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/jpeg"
	"net/http"
	"strconv"
	"time"

	"screen-dvr/internal/db"
	"screen-dvr/internal/eventlog"
)

const (
	// minCut is the smallest side of a cutout in pixels.
	minCut = 16
	// cutQuality keeps the text of a cutout readable: it has been through the
	// JPEG of the recording once already.
	cutQuality = 90
	// uploadTimeout is for a picture over a slow line.
	uploadTimeout = time.Minute
)

func (s *Server) getPins(r *http.Request) (any, error) {
	_, from, to, err := dayOf(r)
	if err != nil {
		return nil, err
	}
	return db.PinsBetween(from, to)
}

func (s *Server) postPin(r *http.Request) (any, error) {
	var in db.Pin
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	whole := in.X == 0 && in.Y == 0 && in.W == 0 && in.H == 0
	if !whole && (in.X < 0 || in.Y < 0 || in.W < minCut || in.H < minCut) {
		return nil, invalid("Der Ausschnitt ist zu klein.")
	}
	ok, err := db.AddPin(in)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, invalid("Dieses Bild gibt es nicht mehr.")
	}
	return nil, nil
}

func pinOf(r *http.Request) (db.Pin, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err == nil {
		var p db.Pin
		var ok bool
		if p, ok, err = db.GetPin(id); ok {
			return p, nil
		}
	}
	if err != nil {
		return db.Pin{}, err
	}
	return db.Pin{}, invalid("Dieses Bild ist nicht mehr gemerkt.")
}

func (s *Server) deletePin(r *http.Request) (any, error) {
	p, err := pinOf(r)
	if err != nil {
		return nil, err
	}
	return nil, db.DeletePin(p.ID)
}

func (s *Server) getPinImage(w http.ResponseWriter, r *http.Request) {
	p, err := pinOf(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	data, err := pinImage(p)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(data)
}

// pinImage is the picture of a pin as JPEG, cut to what was chosen.
func pinImage(p db.Pin) ([]byte, error) {
	data, err := db.LoadJPEG(p.ShotID)
	if err != nil || p.W == 0 {
		return data, err
	}
	img, err := jpeg.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	cut := image.Rect(p.X, p.Y, p.X+p.W, p.Y+p.H).Add(img.Bounds().Min).Intersect(img.Bounds())
	if cut.Empty() {
		return nil, errors.New("Der Ausschnitt liegt außerhalb des Bildes.")
	}
	out := image.NewRGBA(image.Rect(0, 0, cut.Dx(), cut.Dy()))
	draw.Draw(out, out.Bounds(), img, cut.Min, draw.Src)
	var buf bytes.Buffer
	err = jpeg.Encode(&buf, out, &jpeg.Options{Quality: cutQuality})
	return buf.Bytes(), err
}

// uploadPin puts the picture of a pin to an entry in ActaTempus.
func (s *Server) uploadPin(r *http.Request) (any, error) {
	var in struct {
		EntryID string `json:"entryId"`
	}
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	if in.EntryID == "" {
		return nil, invalid("Für das Bild fehlt der Eintrag.")
	}
	p, err := pinOf(r)
	if err != nil {
		return nil, err
	}
	if p.EntryID != "" {
		return nil, invalid("Das Bild ist schon in ActaTempus.")
	}
	// Not the page's request: the picture still arrives when the person moves
	// on, and the pin then knows it.
	return nil, s.attach(context.WithoutCancel(r.Context()), p, in.EntryID)
}

func (s *Server) attach(ctx context.Context, p db.Pin, entryID string) error {
	data, err := pinImage(p)
	if err != nil {
		return err
	}
	client, err := s.client()
	if err != nil {
		return invalid(err.Error())
	}
	ctx, cancel := context.WithTimeout(ctx, uploadTimeout)
	defer cancel()
	name := fmt.Sprintf("Bildschirm %s.jpg", time.UnixMilli(p.At).Format("2006-01-02 15.04.05"))
	if err := client.Attach(ctx, entryID, name, data); err != nil {
		return err
	}
	eventlog.Add("Bild an ActaTempus gegeben: %s", name)
	return db.PinUploaded(p.ID, entryID)
}

// attachKept gives an entry that had to wait the pictures kept for its time.
// What does not arrive stays kept and can be sent from the page.
func (s *Server) attachKept(ctx context.Context, op db.Op, entryID string) {
	pins, err := db.PinsBetween(time.UnixMilli(op.Start), time.UnixMilli(op.End))
	for _, p := range pins {
		if err == nil && p.EntryID == "" {
			err = s.attach(ctx, p, entryID)
		}
	}
	if err != nil {
		eventlog.Add("Bilder zur Buchung: %v", err)
	}
}
