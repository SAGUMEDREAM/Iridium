package api

// A person of this node bound to one of a linked node (docs/link.md "账号绑定"): one person on
// both, its name and face one of the two, its grant on each machine the higher of the two's.

// BindState: sent, asked there by the login here (待确认); bound.
type BindState string

const (
	BindSent  BindState = "sent"
	BindBound BindState = "bound"
)

// Bind is one pair, carried as "binds" (Binds): every caller has the bound ones, a login its own
// sent one too. Here "<self>/<login>", There "<peer>/<login>"; Peer the other node (its name here
// PeerName); NameNode, FaceNode: whose name and face the pair shows (a node ID of the two), Name
// and Avatar that name and face; HereName, ThereName, HereAvatar, ThereAvatar each login's own.
type Bind struct {
	Here        string    `json:"here"`
	There       string    `json:"there"`
	Peer        string    `json:"peer"`
	PeerName    string    `json:"peerName"`
	State       BindState `json:"state"`
	NameNode    string    `json:"nameNode,omitempty"`
	FaceNode    string    `json:"faceNode,omitempty"`
	Name        string    `json:"name"`
	Avatar      string    `json:"avatar,omitempty"`
	HereName    string    `json:"hereName"`
	ThereName   string    `json:"thereName"`
	HereAvatar  string    `json:"hereAvatar,omitempty"`
	ThereAvatar string    `json:"thereAvatar,omitempty"`
}

// Binds is the carried state "binds".
type Binds struct {
	Binds []Bind `json:"binds"`
}

// NewBind is POST /v1/internal/binds: the caller asks There, a login of a linked node, to be bound
// to it (asked there, in its 请求).
type NewBind struct {
	There string `json:"there"`
}

// BindLooks is PUT /v1/internal/binds/looks: whose name and face the caller's pair with There
// shows (a node ID of the two; "" as it is). The same at both nodes.
type BindLooks struct {
	There    string `json:"there"`
	NameNode string `json:"nameNode,omitempty"`
	FaceNode string `json:"faceNode,omitempty"`
}

// BindChange is how one login's tier changes on one machine as a pair is bound: the machine's
// node name, the login's name, its tier before and after (access.Tier).
type BindChange struct {
	Node string `json:"node"`
	Who  string `json:"who"`
	From string `json:"from"`
	To   string `json:"to"`
}

// BindNeed is a link_bind need's (Need.Bind): the login there (There, its Name and Avatar, its
// node's name Node, its Tier there), the login asked here (Here, HereName, HereAvatar, HereTier),
// and each machine whose tier changes.
type BindNeed struct {
	There      string       `json:"there"`
	Name       string       `json:"name"`
	Avatar     string       `json:"avatar,omitempty"`
	Node       string       `json:"node"`
	Tier       string       `json:"tier"`
	Here       string       `json:"here"`
	HereName   string       `json:"hereName"`
	HereAvatar string       `json:"hereAvatar,omitempty"`
	HereNode   string       `json:"hereNode"`
	HereTier   string       `json:"hereTier"`
	Changes    []BindChange `json:"changes"`
}

// PeerBind is POST /v1/internal/link/binds, between two linked nodes, as the login From of the
// calling node (its login there): Op ask (From asks To, a login here, to be bound: Name, Tier at
// its node, Changes the tier changes there), yes, no (To answered From's ask), drop (unbound),
// looks (NameNode, FaceNode set); at (a message Seq of Channel, as the receiver keys it, names the
// pair: Everyone, by @全体成员), read (the pair read Channel up to Seq).
type PeerBind struct {
	Channel  string `json:"channel,omitempty"`
	Seq      int64  `json:"seq,omitempty"`
	Everyone bool   `json:"everyone,omitempty"`
	Op       string       `json:"op"`
	From     string       `json:"from"`
	To       string       `json:"to"`
	Name     string       `json:"name,omitempty"`
	Tier     string       `json:"tier,omitempty"`
	Changes  []BindChange `json:"changes,omitempty"`
	NameNode string       `json:"nameNode,omitempty"`
	FaceNode string       `json:"faceNode,omitempty"`
}
