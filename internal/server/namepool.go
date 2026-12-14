package server

import (
	"cmp"
	"encoding/json"
	"errors"
	"math/rand/v2"
	"net/http"
	"net/url"
	"strings"
	"unicode"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/channel"
	"github.com/kumoSleeping/iridium/internal/ctx/assemble"
	"github.com/kumoSleeping/iridium/internal/deliver"
	"github.com/kumoSleeping/iridium/internal/gate"
	"github.com/kumoSleeping/iridium/internal/place"
	"github.com/kumoSleeping/iridium/internal/store"
)

// namePoolLowWater triggers a one-shot low-pool notice on a newly created agent's next turn.
const namePoolLowWater = 5

func (s *Server) namePoolRoutes(mux *http.ServeMux) {
	poolPath := func(*http.Request) string { return "/v1/internal/utils/names" }
	canRead := func(c caller) bool { return s.hasAll(c) || s.linkRights(c).All }
	mux.HandleFunc("GET /v1/internal/utils/names", s.nodeGuard(poolPath, poolNodeJSON, canRead, s.getNamePool))
	mux.HandleFunc("POST /v1/internal/utils/names", s.nodeGuard(poolPath, nil, s.canAdmin, s.addNamePool))
	mux.HandleFunc("DELETE /v1/internal/utils/names", s.nodeGuard(poolPath, nil, s.canAdmin, s.removeNamePool))
	avatarPath := func(r *http.Request) string { return poolAvatarPath(r.PathValue("name")) }
	mux.HandleFunc("GET /v1/internal/utils/names/{name}/avatar", s.nodeGuard(avatarPath, nil, canRead, s.poolAvatar))
	groups := func(*http.Request) string { return "/v1/internal/utils/names/groups" }
	mux.HandleFunc("POST /v1/internal/utils/names/groups", s.nodeGuard(groups, poolNodeJSON, s.canAdmin, s.changePoolGroup))
	mux.HandleFunc("DELETE /v1/internal/utils/names/groups", s.nodeGuard(groups, poolNodeJSON, s.canAdmin, s.changePoolGroup))
}

func poolAvatarPath(name string) string {
	return "/v1/internal/utils/names/" + url.PathEscape(name) + "/avatar"
}

// Keep the same per-login pool read check on a linked node's portraits as on its list.
func poolNodeJSON(n nodeIDs, raw []byte) []byte {
	var pool map[string]any
	if json.Unmarshal(raw, &pool) != nil {
		return raw
	}
	entries, _ := pool["entries"].([]any)
	for _, v := range entries {
		e, _ := v.(map[string]any)
		if avatar, _ := e["avatar"].(string); avatar != "" {
			e["avatar"] = avatar + "&node=" + url.QueryEscape(n.app)
		}
	}
	b, err := json.Marshal(pool)
	if err != nil {
		return raw
	}
	return b
}

func (s *Server) poolAvatar(w http.ResponseWriter, r *http.Request) {
	a, err := s.st.PoolAvatar(r.PathValue("name"))
	if err != nil {
		s.poolError(w, err)
		return
	}
	serveFace(w, r, a.Image, a.Version)
}

func (s *Server) poolError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrNoPoolItem):
		refuse(w, http.StatusNotFound, "not_found", err.Error())
	case errors.Is(err, store.ErrPoolConflict):
		refuse(w, http.StatusConflict, "name_taken", err.Error())
	default:
		s.error(w, err)
	}
}

func (s *Server) namePoolView() (api.NamePool, error) {
	out, err := s.st.NamePool()
	if err != nil {
		return api.NamePool{}, err
	}
	active, err := s.st.ActiveNames()
	if err != nil {
		return api.NamePool{}, err
	}
	holders := map[string]string{}
	for _, a := range active {
		holders[gate.NameKey(a.Name)] = a.Member
	}
	out.Node = s.ownName()
	out.Total = len(out.Entries)
	for i := range out.Entries {
		e := &out.Entries[i]
		if e.Avatar != "" {
			e.Avatar = poolAvatarPath(e.Name) + "?v=" + url.QueryEscape(e.Avatar)
		}
		member, ok := holders[gate.NameKey(e.Name)]
		if !ok {
			out.Free++
			continue
		}
		e.Active, e.UsedEver = true, true
		out.Active++
		if id, ok := s.sessionOf(member); ok {
			e.Session = id
			e.Role = s.st.Profile(store.ChannelProfileKey(id)).Role
			if st, err := s.ss.State(id); err == nil {
				e.Agent, e.Model, e.ActiveColor = st.Agent, st.Model, st.Color
			}
		}
	}
	return out, nil
}

func validPoolGroup(name *string) bool {
	if name == nil {
		return true
	}
	*name = strings.TrimSpace(*name)
	if *name == "默认" {
		*name = ""
	}
	return strings.IndexFunc(*name, unicode.IsControl) < 0
}

func (s *Server) changePoolGroup(w http.ResponseWriter, r *http.Request) {
	var g api.NamePoolGroup
	if !readJSON(w, r, &g) {
		return
	}
	if !validPoolGroup(&g.Name) || !validPoolGroup(&g.PreviousName) || (g.Name == "" && g.PreviousName != "") || (g.Mode != "" && g.Mode != "auto" && g.Mode != "pick" && g.Mode != "off") {
		fail(w, http.StatusBadRequest, "invalid group name or mode (auto, pick, off)")
		return
	}
	var err error
	if r.Method == http.MethodDelete {
		if g.Name == "" {
			fail(w, http.StatusBadRequest, "cannot remove default group")
			return
		}
		err = s.st.RemovePoolGroup(g.Name)
	} else {
		err = s.st.SetPoolGroup(g)
	}
	if err != nil {
		s.poolError(w, err)
		return
	}
	s.getNamePool(w, r)
}

func (s *Server) getNamePool(w http.ResponseWriter, r *http.Request) {
	view, err := s.namePoolView()
	if err != nil {
		s.error(w, err)
		return
	}
	reply(w, http.StatusOK, view)
}

func (s *Server) addNamePool(w http.ResponseWriter, r *http.Request) {
	var req api.NamePoolAdd
	if !readJSON(w, r, &req) {
		return
	}
	var items []api.NamePoolItem
	faces := map[string]store.PoolAvatar{}
	compressed := map[string]store.PoolAvatar{}
	var invalid []string
	for _, name := range req.Names {
		req.Entries = append(req.Entries, api.NamePoolItem{Name: name})
	}
	for key, names := range req.Groups {
		for _, name := range names {
			req.Entries = append(req.Entries, api.NamePoolItem{Name: name, Scopes: []string{key}})
		}
	}
	for _, item := range req.Entries {
		item.Name = strings.TrimSpace(item.Name)
		if item.Name == "" {
			continue
		}
		if !deliver.ValidNick(item.Name) {
			invalid = append(invalid, item.Name)
			continue
		}
		if item.Scopes == nil {
			item.Scopes = req.Scopes
		}
		item.Group = cmp.Or(item.Group, req.Group)
		item.Color = cmp.Or(item.Color, req.Color)
		item.Random = cmp.Or(item.Random, req.Random)
		item.PreviousName = strings.TrimSpace(item.PreviousName)
		if v := cmp.Or(item.Avatar, req.Avatar); v != nil {
			face, ok := compressed[*v]
			if !ok {
				avatar, err := s.faceMade(callerOf(r), *v, place.Place{})
				if err != nil {
					s.error(w, err)
					return
				}
				if avatar.Glyph != "" {
					avatar.Image = glyphImage("pool:"+item.Name, avatar.Glyph, gate.AvatarSize, gate.AvatarSize)
					avatar.Version = "g" + shortHash(avatar.Glyph)
				}
				face = store.PoolAvatar{Image: avatar.Image, Version: avatar.Version}
				compressed[*v] = face
			}
			faces[item.Name] = face
		}
		if !validPoolGroup(item.Group) {
			fail(w, http.StatusBadRequest, "invalid group name")
			return
		}
		if item.Color != nil && *item.Color == "auto" {
			*item.Color = ""
		}
		if !item.Color.Normalize() {
			s.error(w, errColor)
			return
		}
		items = append(items, item)
	}
	if len(items) == 0 && len(invalid) == 0 {
		fail(w, http.StatusBadRequest, "names, entries or groups required")
		return
	}
	added, updated, err := s.st.AddNamePool(items, faces)
	if err != nil {
		s.poolError(w, err)
		return
	}
	view, err := s.namePoolView()
	if err != nil {
		s.error(w, err)
		return
	}
	reply(w, http.StatusOK, api.NamePoolAddResult{
		Node:    view.Node,
		Added:   added,
		Updated: updated,
		Invalid: invalid,
		Total:   view.Total,
		Free:    view.Free,
	})
}

func (s *Server) removeNamePool(w http.ResponseWriter, r *http.Request) {
	var req api.NamePoolRemove
	if !readJSON(w, r, &req) {
		return
	}
	if len(req.Names) == 0 {
		fail(w, http.StatusBadRequest, "names required")
		return
	}
	removed, err := s.st.RemoveNamePool(req.Names)
	if err != nil {
		s.error(w, err)
		return
	}
	view, err := s.namePoolView()
	if err != nil {
		s.error(w, err)
		return
	}
	reply(w, http.StatusOK, api.NamePoolRemoveResult{
		Node:    view.Node,
		Removed: removed,
		Total:   view.Total,
		Free:    view.Free,
	})
}

// assignPoolNameAndColor respects an explicit nick, then the template's preferred name,
// then the automatic pool. Only an actual draw can trigger a low-pool reminder.
func (s *Server) assignPoolNameAndColor(id string, req api.NewSession, preferred string) (store.PoolAvatar, error) {
	var empty store.PoolAvatar
	if req.Nick != "" && !deliver.NickSyntax(req.Nick) {
		return empty, channel.ErrNick
	}
	if !req.Color.Normalize() {
		return empty, errColor
	}
	used := req.UsedColors
	if req.Color != "" {
		used = nil
	}
	draw, err := s.st.AssignPoolName(store.NameRequest{Session: id, Agent: string(req.Agent), Model: req.Model, Nick: req.Nick, Preferred: preferred, AvoidColors: used})
	if err != nil {
		return empty, err
	}
	color := cmp.Or(req.Color, draw.Color)
	if color == "" {
		color = pickFreeColor(used)
	}
	if err := s.st.SetColor(id, string(color)); err != nil {
		return empty, err
	}
	if draw.Auto && draw.Remaining <= namePoolLowWater && s.relay != nil {
		scope := string(req.Agent)
		if req.Model != "" && scope != "" {
			scope += "/" + req.Model
		}
		s.relay.Note(id, assemble.NamePoolLow(s.ownName(), draw.Remaining, scope, draw.Name == ""))
	}
	return draw.Avatar, nil
}

func pickFreeColor(used map[api.Color]bool) api.Color {
	var free []api.Color
	for _, c := range api.Colors {
		if !used[c] {
			free = append(free, c)
		}
	}
	if len(free) == 0 {
		free = api.Colors
	}
	return free[rand.IntN(len(free))]
}
