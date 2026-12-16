package server

import (
	"encoding/json"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/session"
)

const approvalWakePrefix = "approval-wake:"

// A card ID can be a one-use credential confirmation. Keep only an
// independent receipt ID, the source call and a typed outcome.
type savedApproval struct {
	ID      string       `json:"id"`
	Kind    api.NeedKind `json:"kind"`
	Session string       `json:"session"`
	Turn    string       `json:"turn"`
	Input   string       `json:"input"`
	Outcome string       `json:"outcome,omitempty"`
}

func canTrackApproval(kind api.NeedKind) bool {
	switch kind {
	case api.NeedSecretSet, api.NeedSecretUse, api.NeedAppMake, api.NeedAppToken, api.NeedComputerJoin:
		return true
	}
	return false
}

func (s *Server) bindApproval(n api.Need) api.Need {
	if n.Session == "" || !canTrackApproval(n.Kind) {
		return n
	}
	if call, ok := s.route.WorkChannel(n.Session); ok && call.Turn != "" && call.Seq > 0 {
		if calls, err := s.st.TurnCalls(n.Session, call.Turn); err == nil && len(calls) > 0 &&
			calls[0].Ir == call.Ir && calls[0].Channel == call.Channel {
			n.GrantTurn, n.GrantInput = call.Turn, calls[0].Input
			if n.GrantInput != "" {
				n.ResumeID = session.NewInputID()
			}
		}
	}
	return n
}

func (cs *needs) keepApproval(n api.Need, outcome string) {
	if cs.grants == nil || n.ResumeID == "" || n.GrantTurn == "" {
		return
	}
	b, err := json.Marshal(savedApproval{
		ID: n.ResumeID, Kind: n.Kind, Session: n.Session, Turn: n.GrantTurn, Input: n.GrantInput, Outcome: outcome,
	})
	if err == nil {
		err = cs.grants.Keep(approvalWakePrefix+n.ResumeID, string(b))
	}
	if err != nil {
		cs.logf("server: saving approval continuation: %v", err)
	}
}

func (cs *needs) forgetApproval(id string) {
	if cs.grants == nil || id == "" {
		return
	}
	if err := cs.grants.ForgetKept(approvalWakePrefix + id); err != nil {
		cs.logf("server: retiring approval continuation: %v", err)
	}
}

func (cs *needs) restoreApprovals(send func(api.Need, string) bool) {
	rows, err := cs.grants.KeptUnder(approvalWakePrefix)
	if err != nil {
		cs.logf("server: restoring approval continuations: %v", err)
		return
	}
	for key, b := range rows {
		var a savedApproval
		if json.Unmarshal([]byte(b), &a) != nil || key != approvalWakePrefix+a.ID || !canTrackApproval(a.Kind) ||
			a.ID == "" || a.Session == "" || a.Turn == "" || a.Input == "" {
			_ = cs.grants.ForgetKept(key)
			continue
		}
		// These cards and their one-use grants belong to the old process.
		if a.Outcome == "" || a.Kind == api.NeedSecretUse && a.Outcome == "allowed" {
			a.Outcome = "expired"
		}
		n := api.Need{Kind: a.Kind, Session: a.Session, GrantTurn: a.Turn, GrantInput: a.Input, ResumeID: a.ID}
		if send(n, a.Outcome) {
			cs.forgetApproval(a.ID)
		}
	}
}

func (cs *needs) finishApproval(n api.Need, outcome string) {
	if n.ResumeID != "" && cs.onApprovalResolved != nil && cs.onApprovalResolved(n, outcome) {
		cs.forgetApproval(n.ResumeID)
	}
}
