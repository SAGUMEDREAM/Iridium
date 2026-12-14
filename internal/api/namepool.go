package api

// NamePoolGroup is a category in the shared pool. Mode controls automatic selection.
// The empty string identifies the default group.
type NamePoolGroup struct {
	Name         string `json:"name"`
	Mode         string `json:"mode,omitempty"`         // auto, pick, off
	PreviousName string `json:"previousName,omitempty"` // rename on update
}

// NamePoolEntry is one name. Color belongs to the name, ActiveColor to its current holder.
type NamePoolEntry struct {
	Name        string   `json:"name"`
	Group       string   `json:"group,omitempty"`
	Role        string   `json:"role,omitempty"`
	ActiveColor Color    `json:"activeColor,omitempty"`
	Avatar      string   `json:"avatar,omitempty"`
	Random      bool     `json:"random"`
	Scopes      []string `json:"scopes,omitempty"`
	UsedEver    bool     `json:"usedEver,omitempty"`
	Active      bool     `json:"active,omitempty"`
	Session     string   `json:"session,omitempty"`
	Agent       Agent    `json:"agent,omitempty"`
	Model       string   `json:"model,omitempty"`
	Color       Color    `json:"color,omitempty"`
	CreatedAt   int64    `json:"createdAt,omitempty"`
}

// NamePool is GET /v1/internal/utils/names.
type NamePool struct {
	Node    string          `json:"node,omitempty"`
	Entries []NamePoolEntry `json:"entries"`
	Groups  []NamePoolGroup `json:"groups"`
	Total   int             `json:"total"`
	Active  int             `json:"active"`
	Free    int             `json:"free"`
}

// NamePoolItem updates just the supplied fields of one name. Use scope "*" for all agents.
type NamePoolItem struct {
	PreviousName string   `json:"previousName,omitempty"`
	Avatar       *string  `json:"avatar,omitempty"`
	Random       *bool    `json:"random,omitempty"`
	Name         string   `json:"name"`
	Group        *string  `json:"group,omitempty"`
	Color        *Color   `json:"color,omitempty"`
	Scopes       []string `json:"scopes,omitempty"`
}

// NamePoolAdd is POST /v1/internal/utils/names: either a flat list with optional scopes,
// or a scoped map {"*": [...], "claude": [...], "agy/gemini-*": [...]}.
// Missing fields keep the existing values. Entries can override defaults per name.
type NamePoolAdd struct {
	Avatar  *string             `json:"avatar,omitempty"`
	Random  *bool               `json:"random,omitempty"`
	Group   *string             `json:"group,omitempty"`
	Color   *Color              `json:"color,omitempty"`
	Entries []NamePoolItem      `json:"entries,omitempty"`
	Names   []string            `json:"names,omitempty"`
	Scopes  []string            `json:"scopes,omitempty"`
	Groups  map[string][]string `json:"groups,omitempty"`
}

// NamePoolAddResult is the response of POST /v1/internal/utils/names.
type NamePoolAddResult struct {
	Node    string   `json:"node,omitempty"`
	Added   int      `json:"added"`
	Updated int      `json:"updated"`
	Invalid []string `json:"invalid,omitempty"`
	Total   int      `json:"total"`
	Free    int      `json:"free"`
}

// NamePoolRemove is DELETE /v1/internal/utils/names.
type NamePoolRemove struct {
	Names []string `json:"names"`
}

// NamePoolRemoveResult is the response of DELETE /v1/internal/utils/names.
type NamePoolRemoveResult struct {
	Node    string `json:"node,omitempty"`
	Removed int    `json:"removed"`
	Total   int    `json:"total"`
	Free    int    `json:"free"`
}
