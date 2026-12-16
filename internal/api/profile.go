package api

// Profiles and roles (docs/channels.md "资料", "角色").

// The kinds of card.
const (
	CardKindAgent   = "agent"
	CardKindPerson  = "person"
	CardKindApp     = "app"
	CardKindChannel = "channel"
)

// Profile is the card of a member or of a channel. ID: an agent's member ("agent:<session>"), a
// person's or an app's user id, a channel's id. Name: what it is shown as (an agent's own name,
// else its model's or its kind's; a login's name, a channel's name). AgentName: an agent's own
// name, "" till it chooses one (docs/channels.md "称呼", kumo, 2026-12-06). Avatar: where the image is fetched ("/v1/…"), or an emoji,
// or a colour ("#2f4f6f"); "" none. No background: its card's banner is its face's colours
// (kumo, 2026-11-25). Persona: an agent's own words on how it works,
// in its system prompt (otae, 2026-11-21). Color: an agent's colour, its session's colour tag,
// drawn over its name ("" none; kumo, 2026-12-08). Model: what an agent runs as. No
// live binding: Role is the label copied with the agent's persona.
type Profile struct {
	ID        string   `json:"id"`
	Kind      string   `json:"kind"`
	Name      string   `json:"name,omitempty"`
	AgentName string   `json:"agentName,omitempty"`
	Role      string   `json:"role,omitempty"`
	Persona   string   `json:"persona,omitempty"`
	Avatar    string   `json:"avatar,omitempty"`
	Color     Color    `json:"color,omitempty"`
	Session   string   `json:"session,omitempty"`
	Agent     Agent    `json:"agent,omitempty"`
	Model     string   `json:"model,omitempty"`
	Status    Status   `json:"status,omitempty"`
	Need      string   `json:"need,omitempty"`
	NeedFor   []string `json:"needFor,omitempty"`
	NeedNames []string `json:"needNames,omitempty"`
	// Mine: the caller may change it.
	Mine bool `json:"mine,omitempty"`
}

// ProfilePatch changes a profile; a nil field stays. Name: an agent's own name, a channel's name.
// Avatar: an image (a data: URL or
// base64; for the host's own ir, a file's path), an emoji, a colour ("#2f4f6f"), or "" for none.
// Role: copy a role's label and persona without renaming the agent. Color: its session's
// colour tag, set as the list's row sets it (SessionPatch.Color).
type ProfilePatch struct {
	Name    *string `json:"name,omitempty"`
	Role    *string `json:"role,omitempty"`
	Persona *string `json:"persona,omitempty"`
	Avatar  *string `json:"avatar,omitempty"`
	Color   *Color  `json:"color,omitempty"`
}

// ChannelPatch changes the channel card, its working directory, or its one-line "needs you" note.
type ChannelPatch struct {
	ProfilePatch `tstype:",extends"`
	Cwd          *string `json:"cwd,omitempty"`
	Need         *string `json:"need,omitempty"`
}

// PersonaMax is how many characters a persona may have.
const (
	PersonaMax = 5000
)

// Self is what an agent's ir is told of itself (GET internal/self): its card, the channels it is
// in, and the contexts it had before it was cleared. A person gets the card alone.
type Self struct {
	Profile  `tstype:",extends"`
	Channels []MeChannel `json:"channels,omitempty"`
	Before   []MeBefore  `json:"before,omitempty"`
}

// MeChannel is a channel the agent is a member of: when it last spoke there (ms; 0 never), the others
// who spoke around then, the head of what it said.
type MeChannel struct {
	Channel string   `json:"channel"`
	Name    string   `json:"name,omitempty"`
	At      int64    `json:"at,omitempty"`
	With    []string `json:"with,omitempty"`
	Last    string   `json:"last,omitempty"`
}

// MeBefore is a context the agent had before: the session it was, when it was cleared (ms),
// how many turns it had, the head of its first message.
type MeBefore struct {
	Session string `json:"session"`
	At      int64  `json:"at"`
	Turns   int    `json:"turns,omitempty"`
	First   string `json:"first,omitempty"`
}

// Favorites are the channels the caller favoured (GET/PUT internal/favorites), in its order. Its
// own alone; PUT gives the whole list.
type Favorites struct {
	Channels []string `json:"channels"`
	// Color: the colour tag of the favorites' folder, the caller's own (PATCH); none: untagged.
	Color Color `json:"color,omitempty"`
	// Name: what the caller named its favorites (PATCH); none: the page's own (收藏).
	Name string `json:"name,omitempty"`
	// Hidden: the groups the caller hid from its own list (PATCH; kumo #428), drawn in 已隐藏:
	// "<id>" of this Iridium's, "<node>/<id>" of another's. Others' lists unchanged.
	Hidden []string `json:"hidden,omitempty"`
}

// FavoritesPatch changes the caller's favorites' colour tag or name ("" takes either off).
type FavoritesPatch struct {
	Color *Color  `json:"color,omitempty"`
	Name  *string `json:"name,omitempty"`
	// Hidden: the caller's hidden groups made these (Favorites.Hidden); [] shows them all.
	Hidden *[]string `json:"hidden,omitempty"`
}

// FavoritesNameMax is the longest name of the favorites, in characters.
const FavoritesNameMax = 40

// Recall asks what the records say of Q (POST internal/recall): the messages of the channels an
// agent is in, every kind of them (a person's words, an agent's as it went and its last, an ask,
// an error); All: every channel it sees. The page's search asks the same (All: every channel its
// login sees). The latest first, Limit of them (at most RecallMax); Before: the next page, those
// before the last hit's Key.
type Recall struct {
	Q      string `json:"q"`
	All    bool   `json:"all,omitempty"`
	Limit  int    `json:"limit,omitempty"`
	Before int64  `json:"before,omitempty"`
}

// RecallMax is the most hits a recall gives at a time.
const RecallMax = 50

// RecallHit is one message found: Kind "message" (Channel, Seq: read it whole with Get).
// Head: its words around the first found, "…" where cut. Key: a message's place
// among those found, newer higher (Recall.Before).
type RecallHit struct {
	Kind    string `json:"kind"`
	Channel string `json:"channel,omitempty"`
	Name    string `json:"name,omitempty"`
	Seq     int64  `json:"seq,omitempty"`
	Who     string `json:"who,omitempty"`
	At      int64  `json:"at"`
	Head    string `json:"head"`
	Get     string `json:"get,omitempty"`
	Key     int64  `json:"key,omitempty"`
}

// MemberAccess summarizes a person's effective access on this node (either on "host" for a local
// login or on "link:<id>" for a linked peer's login), and whether the caller can edit it in place.
type MemberAccess struct {
	Machine string  `json:"machine"`
	Master  bool    `json:"master,omitempty"`
	Admin   bool    `json:"admin,omitempty"`
	Bash    bool    `json:"bash,omitempty"`
	All     bool    `json:"all,omitempty"`
	Guilds  []int64 `json:"guilds,omitempty"`
	Manage  bool    `json:"manage,omitempty"`
}

// MemberCard is a member looked up (GET internal/members/{who}): its card, the channels the
// caller shares with it, the last things it said there.
type MemberCard struct {
	Profile  `tstype:",extends"`
	Channels []MeChannel   `json:"channels,omitempty"`
	Said     []RecallHit   `json:"said,omitempty"`
	Access   *MemberAccess `json:"access,omitempty"`
}

// Role is a card kept to start sessions from (docs/channels.md "角色"): its name (a label, never
// its sessions': one line, at most 32 characters, may be empty; cards may share one), what it runs (Agent, its default Model, Effort and dsh's
// Preset; Agent "": a generic card, none of these, for an agent picked at the start), its card (Persona, Avatar as
// Profile's; no intro: what it does each of its sessions writes, otae, 2026-11-23). ModelName: the
// model as shown. Effort: the thinking effort its sessions start at unless the start picks one
// ("": the agent's own; kumo, 2026-12-08: a role is a quick preset, its effort with it). No mode.
// Attach: the key its sessions start with pressed, as NewSession.Attach (one button's id of the
// agent's AgentChoices.attached: Claude's "claude.ultracode", a dsh plugin's; "": none).
// AgentName: the name its agents go by, reserved for them (no draw gives it; one card alone keeps
// it); "": drawn from the pool. Color: its card's tag. Folder: where the roles page keeps it, ""
// none, else "a" or "a/b" (two levels at most; each segment one line, at most 32 characters,
// trimmed, not empty). Used: when the caller
// last started a session as it (ms; its own, kumo, 2026-12-07), 0 never.
type Role struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	AgentName string `json:"agentName,omitempty"`
	Agent     Agent  `json:"agent"`
	Model     string `json:"model,omitempty"`
	ModelName string `json:"modelName,omitempty"`
	Effort    string `json:"effort,omitempty"`
	Preset    string `json:"preset,omitempty"`
	Attach    string `json:"attach,omitempty"`
	Color     Color  `json:"color,omitempty"`
	Folder    string `json:"folder,omitempty"`
	Persona   string `json:"persona,omitempty"`
	Avatar    string `json:"avatar,omitempty"`
	Used      int64  `json:"used,omitempty"`
}

// HostPersona is a persona an agent's host has where it runs, to take as a persona of
// Iridium's (GET internal/personas; docs/exec.md agent.personas): all of it from the host, none
// when no host gives any. Machine: where (""; this computer), MachineName as shown; Text, the
// whole of it; From, where it is from, as the host names it.
type HostPersona struct {
	Machine     string `json:"machine,omitempty"`
	MachineName string `json:"machineName,omitempty"`
	Agent       Agent  `json:"agent"`
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Text        string `json:"text"`
	From        string `json:"from,omitempty"`
}

// NewRole keeps a role (存为角色): from Session (its agent, model, effort, preset, start key and card as they
// are now: copies; the session is none of the role's), else from the fields given (no Agent:
// a generic card). Over: the role (its ID, agentName or a name one card has) the session is kept as in place of what it
// was (its name kept unless Name is given); "" a new one.
type NewRole struct {
	Session string `json:"session,omitempty"`
	Over    string `json:"over,omitempty"`
	Role    `tstype:",extends"`
}

// RolePatch changes a role; a nil field stays. Avatar as ProfilePatch's.
type RolePatch struct {
	Agent     *Agent   `json:"agent,omitempty"`
	Name      *string  `json:"name,omitempty"`
	AgentName *string  `json:"agentName,omitempty"`
	Model     *string  `json:"model,omitempty"`
	Effort    *string  `json:"effort,omitempty"`
	Preset    *string  `json:"preset,omitempty"`
	Attach    *string  `json:"attach,omitempty"`
	Color     *Color   `json:"color,omitempty"`
	Folder    *string  `json:"folder,omitempty"`
	Persona   *string  `json:"persona,omitempty"`
	Avatar    *string  `json:"avatar,omitempty"`
	Sort      *float64 `json:"sort,omitempty"`
}
