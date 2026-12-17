package api

// Settings is GET /v1/internal/settings: the config file's fields the settings page edits (plan "运行",
// "网页"). PUT /v1/internal/settings takes a SettingsPatch and answers the whole again.
type Settings struct {
	// IdleReap: a hosted agent idle this long is stopped (its session stays), as "1h"; "0" never.
	IdleReap string `json:"idleReap"`
	// Modes: the approval mode a new session of each agent starts in; an agent left out starts in
	// its own default.
	Modes map[string]string `json:"modes"`
	// Lang: the user's language, as a web page's settings last set it ("zh", "en"; "" not yet):
	// hosted agents are told it from their next start.
	Lang string `json:"lang"`
	// Beta: Beta 更新, betas (b.1a2b3c4) offered as updates too, wherever the update is looked
	// for (config update.beta; kumo, 2026-12-09). Off: stable releases only.
	Beta bool `json:"beta"`
	// Sync: 同步更新, the linked Iridiums (their apps here) this one updates with, both ways (config
	// update.sync; docs/link.md "同步更新"); set by PUT internal/apps/{id}/sync, never here.
	Sync []string `json:"sync"`
	// CUProxy is the icu proxy sub-model configuration (keys live in secrets, never here).
	CUProxy CUProxySettings `json:"cuProxy"`
}

// CUProxySettings is the live icu proxy configuration exposed by GET /v1/internal/settings.
type CUProxySettings struct {
	Engine           string `json:"engine,omitempty"`
	Provider         string `json:"provider,omitempty"`
	Model            string `json:"model,omitempty"`
	BaseURL          string `json:"baseUrl,omitempty"`
	Secret           string `json:"secret,omitempty"`
	Ready            bool   `json:"ready"`
	ResolvedEngine   string `json:"resolvedEngine"`
	ResolvedProvider string `json:"resolvedProvider"`
	ResolvedModel    string `json:"resolvedModel"`
	ResolvedSecret   string `json:"resolvedSecret,omitempty"`
}

// CUProxyPatch updates CUProxy fields in config.json.
type CUProxyPatch struct {
	Engine   *string `json:"engine,omitempty"`
	Provider *string `json:"provider,omitempty"`
	Model    *string `json:"model,omitempty"`
	BaseURL  *string `json:"baseUrl,omitempty"`
	Secret   *string `json:"secret,omitempty"`
}

// SyncSet is PUT /v1/internal/apps/{id}/sync: 同步更新 with that Iridium on or off, on both sides.
type SyncSet struct {
	On bool `json:"on"`
}

// SettingsPatch changes what it gives and nothing else. A mode "" goes back to the agent's own.
type SettingsPatch struct {
	IdleReap *string           `json:"idleReap,omitempty"`
	Modes    map[string]string `json:"modes,omitempty"`
	Lang     *string           `json:"lang,omitempty"`
	Beta     *bool             `json:"beta,omitempty"`
	CUProxy  *CUProxyPatch     `json:"cuProxy,omitempty"`
}
