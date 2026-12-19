package server

import (
	"encoding/json"
	"slices"
	"strings"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/gate"
)

// What another Iridium shares here (docs/link.md): the logins it was paired with, kept by app.

func sharesKey(app string) string { return "shares:" + app }

// shared notes that app shares logins here.
func (s *Server) shared(app string, logins []string) {
	have := s.sharesOf(app)
	for _, l := range logins {
		if !slices.Contains(have, l) {
			have = append(have, l)
		}
	}
	b, _ := json.Marshal(have)
	if err := s.st.Keep(sharesKey(app), string(b)); err != nil {
		s.logf("server: what %s shares: %v", app, err)
	}
}

// offeredLogins is the current set for new invitations. The pairing record
// predates any edits to the peer's scope. Use it only until the first snapshot.
func (s *Server) offeredLogins(app string) []string {
	if v, ok := s.receivedAccess.Load(app); ok {
		a := v.(api.LinkAccess)
		if a.On {
			return a.Offered
		}
		return nil
	}
	return s.sharesOf(app)
}

// sharesOf are the logins recorded when app paired here.
func (s *Server) sharesOf(app string) []string {
	var out []string
	if v := s.st.Kept(sharesKey(app)); v != "" {
		_ = json.Unmarshal([]byte(v), &out)
	}
	return out
}

// upgradeShares notes what each Iridium paired before v0.2.101 shares (none noted then): its
// approved logins that are no person of its (their IDs there with ":", or "local") and no seat.
func (s *Server) upgradeShares() error {
	gs, err := s.st.Gate().Load()
	if err != nil {
		return err
	}
	all, err := s.st.Logins()
	if err != nil {
		return err
	}
	for _, e := range gs.Endpoints {
		if e.Kind != gate.KindChannel || e.Type != linkAppType || s.st.Kept(sharesKey(e.ID)) != "" {
			continue
		}
		out := []string{}
		for _, l := range all {
			if l.App == e.ID && !l.ApprovedAt.IsZero() && !strings.Contains(l.ID, ":") && !strings.Contains(l.ID, "~") && l.ID != "local" {
				out = append(out, l.ID)
			}
		}
		b, _ := json.Marshal(out)
		if err := s.st.Keep(sharesKey(e.ID), string(b)); err != nil {
			return err
		}
	}
	return nil
}
