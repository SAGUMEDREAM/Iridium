package server

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"time"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/gate"
	"github.com/kumoSleeping/iridium/internal/ident"
	"github.com/kumoSleeping/iridium/internal/store"
)

// Recheck only work belonging to the changed principal and machine. The
// channel or a different grant can still give access after a list edit.
type accessChange struct {
	machine, who, channel string
}

func (s *Server) enforce(change accessChange) {
	if s.st == nil || s.ch == nil || s.closed.Load() {
		return
	}
	s.enforceBotWork(change)
	target := change.machine
	node, link := strings.CutPrefix(target, "link:")
	if !link {
		node = s.self
	}
	computer := !link && target != store.Host
	affected := func(who, ch, machine string, requiresBash, limited bool) bool {
		if change.channel != "" && change.channel != ch {
			return false
		}
		if change.who != "" && change.who != ident.People(node) && !ident.Matches(change.who, who) && !(computer && s.samePerson(change.who, who)) {
			return false
		}
		n, login, ok := ident.Login(who)
		app := n
		if !ok && !link && !computer {
			n, app, login, ok = ident.BotLogin(who)
		}
		if !ok || login == unknownOrigin {
			return false
		}
		if n != node {
			if !computer {
				return false
			}
			if change.who != "" && !ident.Matches(change.who, who) {
				b, bound := s.boundOf(who)
				if !bound || b.Peer != n {
					return false
				}
			}
		}
		c := caller{Identity: s.identity(app, login, "")}
		c.Limited = limited
		if ch == "" && !computer && machine != "" && machine != gate.HostID {
			return false
		}
		if computer {
			if machine != target {
				return false
			}
			return !s.usesWhole(c, target)
		}
		if link {
			l, ok := s.linkOf(c)
			if !ok || !l.On {
				return true
			}
			if ch != "" && s.grantable(ch) && !s.returnChannel(c, ch) {
				g, ok := s.guildOf(ch)
				if !ok || !l.Shares(g) || !s.linkRights(c).Allows(g) {
					return true
				}
			}
			if requiresBash {
				return !s.usesWhole(c, store.Host)
			}
			return ch == "" && !s.linkRights(c).All
		}
		if app == n {
			if _, ok := s.gate().Endpoint(login); !ok {
				return true
			}
		}
		if ch != "" && s.grantable(ch) {
			if s.inChannel(c, ch) != nil {
				return true
			}
			if !requiresBash {
				return !s.hasAll(c) && !s.entersHere(c, ch)
			}
		}
		if requiresBash {
			return !s.usesWhole(c, store.Host)
		}
		return !s.hasAll(c)
	}
	// The turn owns its input. Taking away a turn does not archive the agent.
	live, err := s.st.KeptUnder("origin:")
	if err != nil {
		s.logf("server: checking active turns: %v", err)
	}
	s.turns.mu.Lock()
	ids := make(map[string]*turnOf, len(live)+len(s.turns.turn))
	for k, v := range live {
		if v != "" {
			ids[strings.TrimPrefix(k, "origin:")] = nil
		}
	}
	for id, t := range s.turns.turn {
		ids[id] = t
	}
	s.turns.mu.Unlock()
	for id, turn := range ids {
		o, ok := s.originOf(id)
		if !ok || o.Login == "" {
			continue
		}
		ch := ""
		remoteCall := false
		if call, ok := s.route.WorkChannel(id); ok {
			remoteCall = link && call.Ir != ""
			ch = call.Channel
		}
		st, _ := s.ss.Where(id)
		if ch == "" {
			ch = st.WorkChannel
		}
		if computer && st.Computer != target && ch != "" {
			if room, ok := s.ch.Channel(ch); ok && room.Machine == target {
				st.Computer = target
			}
		}
		if !affected(o.ID(), ch, st.Computer, remoteCall, o.Limited) {
			continue
		}
		s.turns.mu.Lock()
		same := s.turns.turn[id] == turn
		s.turns.mu.Unlock()
		if !same {
			continue
		}
		ctx, cancel := context.WithTimeout(gate.NewContext(context.Background(), o), 5*time.Second)
		err := s.ss.Interrupt(ctx, id)
		cancel()
		if err != nil {
			s.logf("server: interrupting %s after access change: %v", id, err)
		}
	}
	if change.channel == "" && s.terms != nil {
		s.termSocks.mu.Lock()
		for k := range s.termSocks.open {
			if k.c.linkHoldersSet {
				if s.checkMachine(k.c, cmp.Or(k.computer, store.Host)) != nil {
					k.end()
				}
				continue
			}
			who := s.opener(k.c)
			if id, ok := s.turnIdentity(k.c); ok && s.isLinkCaller(k.c) && id.Login != "" {
				who = s.loginID(id.App, id.Login)
			}
			if affected(who, "", k.computer, true, k.c.Limited) {
				k.end()
			}
		}
		s.termSocks.mu.Unlock()
		for _, t := range s.terms.List() {
			if b := t.LinkCommand; b != nil && b.HoldersSet {
				peer := caller{Identity: s.identity(b.App, b.Agent, ""), linkFor: b.For, linkHolders: b.Holders, linkHoldersSet: true}
				peer.Limited = t.Limited
				if s.checkMachine(peer, cmp.Or(t.Computer, store.Host)) != nil {
					s.terms.Drop(t.ID)
					t.Stop()
				}
				continue
			}
			who := t.Opener
			if t.LinkCommand != nil && t.LinkCommand.For != "" {
				who = t.LinkCommand.For
			}
			if affected(who, "", t.Computer, true, t.Limited) {
				s.terms.Drop(t.ID)
				t.Stop()
			}
		}
		s.linkCbMu.Lock()
		for k, cb := range s.linkCallbacks {
			if affected(cb.origin.ID(), "", "", true, cb.origin.Limited) {
				delete(s.linkCallbacks, k)
			}
		}
		s.linkCbMu.Unlock()
	}
	for _, m := range s.ch.Subscribers() {
		if change.channel != "" && change.channel != m.Channel {
			continue
		}
		on := m.On()
		room, _ := s.ch.Channel(m.Channel)
		keep := slices.DeleteFunc(on, func(t api.Trigger) bool {
			return t.Cron != "" && affected(t.By, m.Channel, room.Machine, false, t.Limited)
		})
		if len(keep) == len(on) {
			continue
		}
		if _, err := s.ch.Change(m.Channel, m.Member, nil, &keep, nil); err != nil {
			s.logf("server: removing cron: %v", err)
			continue
		}
		s.membersChanged(m.Channel)
	}
	scripts, err := s.st.Scripts(change.channel)
	if err != nil {
		s.logf("server: checking commands: %v", err)
	}
	for _, x := range scripts {
		by := byOf(x.Changed)
		who := by.Who
		if who == "" {
			who = by.Member
		}
		room, _ := s.ch.Channel(x.Channel)
		if !affected(who, x.Channel, room.Machine, true, by.Limited) {
			continue
		}
		if err := s.removeScript(x.Channel, x.Name); err != nil {
			s.logf("server: removing command: %v", err)
			continue
		}
		s.scriptsChanged(x.Channel)
	}
	s.refreshTurnHoldersIn(change.channel)
}

func (s *Server) ownCron(c caller, on, old []api.Trigger) {
	for i := range on {
		on[i].By, on[i].Limited = "", false
		if on[i].Cron != "" {
			on[i].By, on[i].Limited = s.opener(c), c.Limited
			for _, existing := range old {
				if existing.Cron == on[i].Cron && existing.Text == on[i].Text && existing.By != "" {
					on[i].By, on[i].Limited = existing.By, existing.Limited
					break
				}
			}
		}
	}
}
