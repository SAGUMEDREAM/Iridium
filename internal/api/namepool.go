package api

// NamePoolEntry is one name of the pool: built in (Builtin) or added. Reserved: the name of the
// role card that keeps it as its agentName (no draw gives it). UsedEver: an agent went by it
// (archived ones too). Active: an agent or login goes by it now; Session, Agent, Model, ActiveColor
// and Role (its card's label) say whose.
type NamePoolEntry struct {
	Name        string `json:"name"`
	Builtin     bool   `json:"builtin,omitempty"`
	Reserved    string `json:"reserved,omitempty"`
	UsedEver    bool   `json:"usedEver,omitempty"`
	Active      bool   `json:"active,omitempty"`
	Session     string `json:"session,omitempty"`
	Agent       Agent  `json:"agent,omitempty"`
	Model       string `json:"model,omitempty"`
	ActiveColor Color  `json:"activeColor,omitempty"`
	Role        string `json:"role,omitempty"`
}

// NamePool is GET /v1/internal/utils/names. Free: the names a draw may give (not active, not reserved).
type NamePool struct {
	Node    string          `json:"node,omitempty"`
	Entries []NamePoolEntry `json:"entries"`
	Total   int             `json:"total"`
	Active  int             `json:"active"`
	Free    int             `json:"free"`
}

// NamePoolAdd is POST /v1/internal/utils/names: names to add.
type NamePoolAdd struct {
	Names []string `json:"names"`
}

// NamePoolAddResult is the response of POST /v1/internal/utils/names. Invalid: names no agent may
// go by, not added.
type NamePoolAddResult struct {
	Node    string   `json:"node,omitempty"`
	Added   int      `json:"added"`
	Invalid []string `json:"invalid,omitempty"`
	Total   int      `json:"total"`
	Free    int      `json:"free"`
}

// NamePoolRemove is DELETE /v1/internal/utils/names: added names to take away (the built-in ones stay).
type NamePoolRemove struct {
	Names []string `json:"names"`
}

// NamePoolRemoveResult is the response of DELETE /v1/internal/utils/names. Builtin: the built-in
// names asked for, not removed.
type NamePoolRemoveResult struct {
	Node    string   `json:"node,omitempty"`
	Removed int      `json:"removed"`
	Builtin []string `json:"builtin,omitempty"`
	Total   int      `json:"total"`
	Free    int      `json:"free"`
}
