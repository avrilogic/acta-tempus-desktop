// Package recorded is what this computer recorded, summed up into blocks. The
// person's own page and an agent that may ask get the same ones.
package recorded

import (
	"time"

	"screen-dvr/internal/blocks"
	"screen-dvr/internal/db"
	"screen-dvr/internal/state"
)

// Time is the recorded time of a day.
type Time struct {
	Segments []blocks.Segment
	rules    []blocks.Rule
}

// Between reads what was recorded in [from, to).
func Between(from, to time.Time) (Time, error) {
	segs, err := db.ActivityBetween(from, to)
	if err != nil {
		return Time{}, err
	}
	rules, err := db.Rules()
	return Time{segs, rules}, err
}

// Public is the time without the windows that a rule calls private. An agent gets
// no more than that.
func (t Time) Public() Time {
	out := Time{rules: t.rules}
	for _, s := range t.Segments {
		if r := blocks.Match(s.Process, s.Title, t.rules); r == nil || !r.Private {
			out.Segments = append(out.Segments, s)
		}
	}
	return out
}

// Blocks sums it up as the person has set it, around what is booked.
func (t Time) Blocks(booked []blocks.Interval, now time.Time) []blocks.Block {
	cfg := state.Config()
	return blocks.Build(t.Segments, t.rules, booked, blocks.Options{
		Gap: time.Duration(cfg.BlockGapMinutes) * time.Minute,
		Min: time.Duration(cfg.BlockMinMinutes) * time.Minute,
		Now: now,
	})
}
