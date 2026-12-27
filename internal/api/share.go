package api

import (
	"errors"
	"net/http"

	"screen-dvr/internal/acta"
	"screen-dvr/internal/config"
	"screen-dvr/internal/eventlog"
	"screen-dvr/internal/share"
	"screen-dvr/internal/state"
)

// shareView is whether agents may read the day from this computer.
type shareView struct {
	On bool `json:"on"`
	// Asked: the person decided about it for this connection.
	Asked bool `json:"asked"`
	share.State
}

func (s *Server) getShare(*http.Request) (any, error) {
	st, err := s.Share.State()
	cfg := state.Config()
	return shareView{cfg.ActaShareDay, cfg.ActaShareDay || cfg.ActaShareAsked, st}, err
}

func (s *Server) putShare(r *http.Request) (any, error) {
	var in struct {
		On bool `json:"on"`
	}
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	if err := s.allow(in.On, true); err != nil {
		return nil, err
	}
	return s.getShare(r)
}

// allow switches the reading on or off. asked: it is what the person said.
func (s *Server) allow(on, asked bool) error {
	if cfg := state.Config(); on == cfg.ActaShareDay && asked == cfg.ActaShareAsked {
		return nil
	}
	before := on
	err := s.change(func(cfg *config.Config) error {
		if on {
			if _, err := s.connection(); err != nil {
				return invalid("Bitte zuerst mit ActaTempus verbinden.")
			}
		}
		before, cfg.ActaShareDay, cfg.ActaShareAsked = cfg.ActaShareDay, on, asked
		return nil
	})
	if before == on {
		return err
	}
	s.Share.Changed()
	if on {
		eventlog.Add("Agenten dürfen jetzt deinen Tag lesen")
	} else {
		eventlog.Add("Agenten dürfen deinen Tag nicht mehr lesen")
	}
	return err
}

// stopSharing ends what the person decided, which is for one connection.
func (s *Server) stopSharing() error {
	return errors.Join(s.allow(false, false), s.Share.Forget())
}

// sharing is the client for the questions of agents.
func (s *Server) sharing() (*acta.Client, error) {
	s.settings.Lock()
	defer s.settings.Unlock()
	if !state.Config().ActaShareDay {
		return nil, share.ErrOff
	}
	return s.connection()
}
