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
	share.State
}

func (s *Server) getShare(*http.Request) (any, error) {
	st, err := s.Share.State()
	return shareView{state.Config().ActaShareDay, st}, err
}

func (s *Server) putShare(r *http.Request) (any, error) {
	var in struct {
		On bool `json:"on"`
	}
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	if err := s.allow(in.On); err != nil {
		return nil, err
	}
	return s.getShare(r)
}

func (s *Server) allow(on bool) error {
	if on == state.Config().ActaShareDay {
		return nil
	}
	before := on
	err := s.change(func(cfg *config.Config) error {
		if on {
			if _, err := s.connection(); err != nil {
				return invalid("Bitte zuerst mit ActaTempus verbinden.")
			}
		}
		before, cfg.ActaShareDay = cfg.ActaShareDay, on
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

// stopSharing ends what the person allowed, which is for one connection.
func (s *Server) stopSharing() error {
	return errors.Join(s.allow(false), s.Share.Forget())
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
