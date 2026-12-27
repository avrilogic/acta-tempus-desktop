package api

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"screen-dvr/internal/acta"
	"screen-dvr/internal/config"
	"screen-dvr/internal/eventlog"
	"screen-dvr/internal/signin"
	"screen-dvr/internal/state"
)

// startSignIn opens the browser for signing in, at the address of the settings
// or at another one.
func (s *Server) startSignIn(r *http.Request) (any, error) {
	var in struct {
		URL string `json:"url"`
	}
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	in.URL = strings.TrimSpace(in.URL)
	if in.URL == "" {
		in.URL = state.Config().ActaURL
	}
	return s.signin.Start(in.URL), nil
}

// acceptSignIn takes the key that a person gave the program in the browser.
func (s *Server) acceptSignIn(ctx context.Context, g signin.Grant) error {
	_, err := s.connect(ctx, login{
		url: g.Server, key: g.Key, signedIn: true,
		moved: g.Asked == state.Config().ActaURL && g.Asked != g.Server,
	})
	if err == nil {
		s.host.Front()
	}
	return err
}

// login is what connects the program to ActaTempus.
type login struct {
	url, key string
	// signedIn: the key came from signing in.
	signedIn bool
	// moved: the server is the one from before under its new address.
	moved bool
}

// connect checks a login with the server and keeps it. The key that it
// replaces goes back.
func (s *Server) connect(ctx context.Context, l login) (acta.Who, error) {
	who, err := s.keep(ctx, l)
	if err != nil {
		return who, err
	}
	s.Share.Changed()
	s.Clock.SyncWithin(actaTimeout)
	eventlog.Add("ActaTempus verbunden: %s", l.url)
	return who, nil
}

func (s *Server) keep(ctx context.Context, l login) (who acta.Who, err error) {
	s.connecting.Lock()
	defer s.connecting.Unlock()
	client, err := acta.New(l.url, l.key, s.version)
	if err != nil {
		return who, invalid(err.Error())
	}
	ctx, cancel := context.WithTimeout(ctx, actaTimeout)
	defer cancel()
	if who, err = client.WhoAmI(ctx); err != nil {
		return who, invalid(err.Error())
	}
	if l.moved {
		if err := s.Clock.Moved(client); err != nil {
			return who, err
		}
	}
	same, err := s.Clock.Knows(client, who)
	if err != nil {
		return who, err
	}
	if !same {
		// Before anything of the new connection counts.
		if err := s.stopSharing(); err != nil {
			return who, err
		}
	}
	if err := s.Clock.Connect(client, who); err != nil {
		return who, err
	}
	err = s.change(func(cfg *config.Config) error {
		old, err := s.keys.Get()
		if err != nil {
			return err
		}
		if err := s.keys.Set(l.key); err != nil {
			return err
		}
		if cfg.ActaSignedIn && old != l.key {
			go s.giveBack(cfg.ActaURL, old)
		}
		cfg.ActaURL, cfg.ActaSignedIn = l.url, l.signedIn
		// Decided meanwhile, about another connection.
		cfg.ActaShareDay, cfg.ActaShareAsked = cfg.ActaShareDay && same, cfg.ActaShareAsked && same
		return nil
	})
	if err != nil {
		return who, err
	}
	return who, s.forgetCatalog()
}

func (s *Server) deleteActa(*http.Request) (any, error) {
	s.signin.Cancel()
	s.connecting.Lock()
	defer s.connecting.Unlock()
	stopped := s.stopSharing()
	deleted := false
	saved := s.change(func(cfg *config.Config) error {
		key, _ := s.keys.Get() // only for giving it back
		if err := s.keys.Delete(); err != nil {
			return err
		}
		deleted = true
		if cfg.ActaSignedIn {
			go s.giveBack(cfg.ActaURL, key)
		}
		cfg.ActaSignedIn, cfg.ActaShareDay, cfg.ActaShareAsked = false, false, false
		return nil
	})
	if !deleted {
		return nil, saved
	}
	return nil, errors.Join(stopped, saved, s.forgetCatalog(), s.Clock.Disconnect())
}

// giveBack ends a key from signing in at the server that made it. Nobody waits
// for that: without a connection the key just expires. One that a person made
// and entered is not ours to end.
func (s *Server) giveBack(server, key string) {
	if key == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), actaTimeout)
	defer cancel()
	if err := acta.GiveBack(ctx, server, key, s.version); err != nil {
		eventlog.Add("Der Zugang von vorher ließ sich in ActaTempus nicht beenden: %v", err)
	}
}
