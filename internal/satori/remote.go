package satori

import (
	"context"
	"encoding/json"
	"strings"
	"time"
)

// Channels another Iridium shares (docs/link.md "重新设计"): their ids here are "<node>/<id>"
// (channel_id, guild_id). A call that names one goes to that Iridium (Forwarder), which answers it
// by its own Satori over this one's link there; the lists here have its channels and groups after
// this one's own (Remotes); its events come by the link's event stream (Put here).

// Forwarder is a Backend that sends a call naming another Iridium's channel or group there: the
// call's body with the node taken off its ids, the answer with the node put on them.
type Forwarder interface {
	Forward(ctx context.Context, c Caller, node, method string, body []byte) (json.RawMessage, error)
}

// Remotes is a Backend that lists the channels and groups other Iridiums share, for c, after
// this one's own (each Iridium asked at most a few seconds; one not connected, as last known).
type Remotes interface {
	RemoteChannels(ctx context.Context, c Caller, all bool) []Channel
	RemoteGuilds(ctx context.Context, c Caller) []Guild
}

// remoteOf is the node a call's body names (channel_id, guild_id, or _data.channel_id: the channel
// of guild.member.*, "<node>/<id>"), and the body with it taken off; ok false: it names none.
func remoteOf(body []byte) (node string, out []byte, ok bool, err error) {
	var m map[string]json.RawMessage
	if len(strings.TrimSpace(string(body))) == 0 || json.Unmarshal(body, &m) != nil {
		return "", body, false, nil
	}
	cut := func(m map[string]json.RawMessage, k, name string) error {
		var id string
		if json.Unmarshal(m[k], &id) != nil || strings.HasPrefix(id, FolderPrefix) {
			return nil
		}
		n, rest, cut := strings.Cut(id, "/")
		if !cut {
			return nil
		}
		if n == "" || rest == "" || node != "" && n != node {
			return bad(name + ": <node>/<id>, of one node")
		}
		node = n
		m[k], _ = json.Marshal(rest)
		return nil
	}
	for _, k := range []string{"channel_id", "guild_id"} {
		if err := cut(m, k, k); err != nil {
			return "", nil, false, err
		}
	}
	// The page asks a channel's members by the channel alone (guild.member.list {_data: {channel_id}}).
	var d map[string]json.RawMessage
	if raw, has := m["_data"]; has && json.Unmarshal(raw, &d) == nil && d != nil {
		if err := cut(d, "channel_id", "_data.channel_id"); err != nil {
			return "", nil, false, err
		}
		m["_data"], _ = json.Marshal(d)
	}
	if node == "" {
		return "", body, false, nil
	}
	out, _ = json.Marshal(m)
	return node, out, true, nil
}

// forward is call method with body of c sent where the body names, if it names another
// Iridium's channel or group: done, its answer.
func (s *Service) forward(ctx context.Context, c Caller, method string, body []byte) (out json.RawMessage, done bool, err error) {
	f, ok := s.b.(Forwarder)
	if !ok {
		return nil, false, nil
	}
	node, body, ok, err := remoteOf(body)
	if err != nil || !ok {
		return nil, err != nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	out, err = f.Forward(ctx, c, node, method, body)
	if err == nil {
		out = nodeFilesIn(out, c.App, c.Login)
	}
	return out, true, err
}

// Put keeps ev, an event of another Iridium's channel (session: its id here, "<node>/<id>"; its
// ids made this one's), in the outbox, for the connections that see that channel (Sees).
func (s *Service) Put(session string, ev Event) {
	ev.SN = 0
	s.out.add(entry{at: time.Now(), session: session, ev: ev})
}

// PutLive is Put for the connections that take messages live (Identify.Live) alone: a message of
// that Iridium's as it is written (docs/link.md "边写边显示"); passing as Live's.
func (s *Service) PutLive(session string, ev Event, passing bool) {
	ev.SN = 0
	s.out.add(entry{at: time.Now(), session: session, ev: ev, to: toLive, passing: passing})
}

// PutWhole is Put for the connections that take messages whole alone: such a message once it is.
func (s *Service) PutWhole(session string, ev Event) {
	ev.SN = 0
	s.out.add(entry{at: time.Now(), session: session, ev: ev, to: toWhole})
}
