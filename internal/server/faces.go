package server

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/kumoSleeping/iridium/internal/api"
)

// The carried state "faces": the version of each face a page draws under a session's or channel's
// id, by "<id>" (its face, avatarOf) and "c:<id>" (as a channel, ?of=channel); "" for one with
// none, which the page draws as its logo without asking. The page asks for
// a face under its own version (?v=), so the answer is kept for good (serveFace), and one face
// changed is the only one asked for again (it was every face, under the count "avatars": the
// sidebar's faces blinked; kumo, 2026-11-23). The sessions the Discovery found that Iridium does
// not host are left out (their state is their transcript, read): the page asks for those under
// the count, as before.
const facesKey = "faces"

// facesChanged tells the pages a face changed: the count "avatars", and the faces' versions.
func (s *Server) facesChanged() {
	s.hub.Set("avatars", s.avatarsSeq.Add(1))
	s.facesSoon()
	// What other Iridiums show of this one (its own face, an offered role's): carried over again.
	if s.links != nil {
		s.links.Faces()
	}
}

// facesSoon works the faces out again shortly: several changes at once, once.
func (s *Server) facesSoon() {
	s.faceMu.Lock()
	defer s.faceMu.Unlock()
	if s.faceDue {
		return
	}
	s.faceDue = true
	time.AfterFunc(100*time.Millisecond, func() {
		s.faceMu.Lock()
		s.faceDue = false
		s.faceMu.Unlock()
		s.hub.Set(facesKey, s.facesNow())
	})
}

// sessionFaceIn writes session id's face version(s) into dst from src (one source of truth for
// publishSessionFace, facesOnList, and facesOf). Returns false if id has no session state.
func (s *Server) sessionFaceIn(dst map[string]string, src faceSrc, id string) bool {
	st, err := s.ss.State(id)
	if err != nil {
		return false
	}
	// An agent's, as its state says where it runs; a channel's, here.
	v := st.Face
	if st.Channel {
		_, v, _ = avatarIn(src, id, st)
	}
	dst[id] = v
	if st.Channel {
		_, cv, _ := s.channelFaceIn(src, id)
		dst["c:"+id] = cv
	}
	return true
}

// facesOnList updates "faces" incrementally for sessions added to or removed from the list
// without re-reading existing sessions on every list tick.
func (s *Server) facesOnList(l []api.Session) {
	now := make(map[string]bool, len(l))
	for _, x := range l {
		if x.Hosted || x.Channel {
			now[x.ID] = true
		}
	}
	s.faceMu.Lock()
	var cur map[string]string
	if raw := s.hub.Get(facesKey); len(raw) > 0 {
		_ = json.Unmarshal(raw, &cur)
	}
	var added []string
	for id := range now {
		delete(s.faceEarly, id)
		if _, ok := cur[id]; !ok {
			added = append(added, id)
		}
	}
	var removed []string
	for id := range s.faceListed {
		if !now[id] {
			if _, early := s.faceEarly[id]; !early {
				removed = append(removed, id)
			}
		}
	}
	s.faceListed = now
	s.faceMu.Unlock()
	if len(added) == 0 && len(removed) == 0 {
		return
	}
	var src faceSrc
	if len(added) > 0 {
		src = s.knownFaces()
	}
	patch := map[string]string{}
	for _, id := range added {
		s.sessionFaceIn(patch, src, id)
	}
	s.faceMu.Lock()
	var next map[string]string
	if raw := s.hub.Get(facesKey); len(raw) > 0 {
		_ = json.Unmarshal(raw, &next)
	}
	if next == nil {
		next = map[string]string{}
	}
	changed := false
	for _, id := range removed {
		if !s.faceListed[id] {
			if _, early := s.faceEarly[id]; !early {
				if _, ok := next[id]; ok {
					delete(next, id)
					changed = true
				}
				if _, ok := next["c:"+id]; ok {
					delete(next, "c:"+id)
					changed = true
				}
			}
		}
	}
	for k, v := range patch {
		if old, ok := next[k]; !ok || old != v {
			next[k] = v
			changed = true
		}
	}
	s.faceMu.Unlock()
	if changed {
		s.hub.Set(facesKey, next)
	}
}

// publishSessionFace puts session id's face version into "faces" immediately on join and holds id
// in faceEarly until the throttled session list includes it, so neither Satori join/work events
// nor an intervening facesSoon rebuild can drop id back to ?v=n<count>.
func (s *Server) publishSessionFace(id string) {
	patch := map[string]string{}
	if !s.sessionFaceIn(patch, s.knownFaces(), id) {
		return
	}
	s.faceMu.Lock()
	if s.faceEarly == nil {
		s.faceEarly = map[string]struct{}{}
	}
	s.faceEarly[id] = struct{}{}
	var cur map[string]string
	if raw := s.hub.Get(facesKey); len(raw) > 0 {
		_ = json.Unmarshal(raw, &cur)
	}
	if cur == nil {
		cur = map[string]string{}
	}
	changed := false
	for k, v := range patch {
		if old, ok := cur[k]; !ok || old != v {
			cur[k] = v
			changed = true
		}
	}
	s.faceMu.Unlock()
	if changed {
		s.hub.Set(facesKey, cur)
	}
}

// facesNow is the state "faces" as it is now.
func (s *Server) facesNow() map[string]string {
	var l []api.Session
	_ = json.Unmarshal(s.hub.Get("list"), &l)
	return s.facesOf(l)
}

func (s *Server) facesOf(l []api.Session) map[string]string {
	out := map[string]string{}
	src := s.knownFaces()
	seen := make(map[string]bool, len(l))
	for _, x := range l {
		if !x.Hosted && !x.Channel {
			continue
		}
		seen[x.ID] = true
		s.sessionFaceIn(out, src, x.ID)
	}
	s.faceMu.Lock()
	var early []string
	for id := range s.faceEarly {
		if seen[id] {
			delete(s.faceEarly, id)
		} else {
			early = append(early, id)
		}
	}
	s.faceMu.Unlock()
	for _, id := range early {
		if !s.sessionFaceIn(out, src, id) {
			s.faceMu.Lock()
			delete(s.faceEarly, id)
			s.faceMu.Unlock()
		}
	}
	return out
}

// facesFor is the state "faces" as caller c sees it: the faces of the channels it sees, as
// avatarGet serves them.
func (s *Server) facesFor(c caller, v []byte) []byte {
	if s.nonGuest(c) {
		return v
	}
	var m map[string]string
	if json.Unmarshal(v, &m) != nil {
		return v
	}
	seen := map[string]bool{}
	for k := range m {
		id := strings.TrimPrefix(k, "c:")
		ok, known := seen[id]
		if !known {
			st, err := s.ss.State(id)
			ok = err == nil && s.seenBy(c, st.Session)
			seen[id] = ok
		}
		if !ok {
			delete(m, k)
		}
	}
	b, _ := json.Marshal(m)
	return b
}
