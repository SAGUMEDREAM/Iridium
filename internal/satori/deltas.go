package satori

import (
	"errors"
	"strings"
)

// LivePrefixes is local to one ordered Link stream. Keep a small window so
// interleaved channels can stream together without retaining whole histories.
type LivePrefixes struct {
	recent [8]prefix
	next   int
}

type prefix struct {
	channel, id, text string
	sn                int64
}

func (p *LivePrefixes) remember(ev Event) {
	m := ev.Message
	if m == nil || ev.Channel == nil || ev.SN == 0 || len(m.Content) > 1<<20 {
		return
	}
	p.recent[p.next] = prefix{ev.Channel.ID, m.ID, m.Content, ev.SN}
	p.next = (p.next + 1) % len(p.recent)
}

// compact runs after rendering for this peer. Snapshots, replacements and
// final edits stay whole. Never modify the event held for replay.
func (p *LivePrefixes) compact(ev Event, passing bool) Event {
	defer p.remember(ev)
	if !passing || ev.Type != "message-updated" || ev.Message == nil || ev.Channel == nil {
		return ev
	}
	for i := range p.recent {
		prev := p.recent[(p.next+len(p.recent)-1-i)%len(p.recent)]
		if prev.sn == 0 || prev.channel != ev.Channel.ID || prev.id != ev.Message.ID {
			continue
		}
		if suffix, ok := strings.CutPrefix(ev.Message.Content, prev.text); ok && len(prev.text) > 64 {
			m := *ev.Message
			m.Content = suffix
			ev.Message = &m
			ev.AppendTo = prev.sn
		}
		break
	}
	return ev
}

// Expand reconstructs an event before advancing the resume cursor. A missing
// base ends the stream: the next connection starts with empty prefix state.
func (p *LivePrefixes) Expand(ev *Event) error {
	if ev.AppendTo != 0 {
		if ev.Type != "message-updated" || ev.Message == nil || ev.Channel == nil {
			return errors.New("link: invalid live edit")
		}
		for _, prev := range p.recent {
			if prev.sn == ev.AppendTo && prev.channel == ev.Channel.ID && prev.id == ev.Message.ID {
				ev.Message.Content = prev.text + ev.Message.Content
				ev.AppendTo = 0
				break
			}
		}
		if ev.AppendTo != 0 {
			return errors.New("link: missing live edit base")
		}
	}
	p.remember(*ev)
	return nil
}
