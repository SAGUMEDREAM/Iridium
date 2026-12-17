package relay

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/ctx/assemble"
	"github.com/kumoSleeping/iridium/internal/ctx/ledger"
	"github.com/kumoSleeping/iridium/internal/gate"
	"github.com/kumoSleeping/iridium/internal/route"
	"github.com/kumoSleeping/iridium/internal/secrets"
	"github.com/kumoSleeping/iridium/internal/session"
)

// Timing 5 (docs/inputs.md "五个时机"): Iridium's events that wake an agent to go on with the
// work it was cut short at, in the channel it was called in: its quota back, Iridium restarted
// while it worked. Each is Iridium's words (tell), with a call of the message it was at, so that
// what it says goes there as for any call.

// QuotaMargin is how long after its quota comes back an agent is told so.
var QuotaMargin = time.Minute

// TerminalState describes the result of reading a tracked terminal's status.
type TerminalState uint8

const (
	TerminalGone TerminalState = iota // removed or no longer accessible
	TerminalRunning
	TerminalExited
	TerminalUnreachable
)

// backs are the timers of the sessions waiting for their quota (ledger.Session.Back).
type backs struct {
	mu     sync.Mutex
	of     map[string]*time.Timer
	closed bool
}

// firstInput separates the input that started the turn from the latest
// message that a reply should reference.
func (r *Relay) firstInput(c route.Call) string {
	if c.Turn != "" {
		if calls, err := r.st.TurnCalls(c.Session, c.Turn); err == nil && len(calls) > 0 {
			return calls[0].Input
		}
	}
	return c.Input
}

// goOn wakes session id's agent with event ev to go on with its work for message seq of channel
// ch, which input after gave it: a call of that message, given Iridium's words as from who sent
// that input.
func (r *Relay) goOn(id, ch string, seq int64, after, ev string) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	if err := r.tell(ctx, id, &route.Call{Channel: ch, Seq: seq}, after, ev); err != nil {
		r.logf("relay: channel %s: waking %s to go on: %v", ch, id, err)
	}
}

// quotaNotice: session n.Session's agent, one this Iridium runs (ownHome), was refused for its
// quota till n.Resets, or (-1) let go on. Refused in a turn of a call here, the call is kept in
// its ledger and it is woken to go on there once the quota is back (QuotaMargin after); let go
// on, nothing waits. One another Iridium runs waits there.
func (r *Relay) quotaNotice(n session.Notice) {
	id := n.Session
	r.lmu.Lock()
	defer r.lmu.Unlock()
	l, had := r.ledger.SessionLedger(id)
	if n.Resets < 0 {
		// An early release supersedes a future timer, never an overdue delivery retry.
		now := time.Now().UnixMilli()
		for link := &l.Back; *link != nil; {
			b := **link
			if b.At > now && !b.Restart && b.Grant == "" && b.Terminal == "" {
				*link = b.Next
				r.putLedger(id, l)
				r.scheduleBack(id, l.Back)
				break
			}
			*link = &b
			link = &b.Next
		}
		return
	}
	if n.Resets == 0 {
		return // when it comes back is not said: not waited for
	}
	c, ok := r.route.Of(id, n.Turn)
	if !ok || c.Ir != "" || !r.log.In(c.Channel, id) {
		return
	}
	if !had {
		l = r.continuationLedger(id)
	}
	r.enqueueBack(id, l, c, n.Resets, false)
}

// enqueueBack records the successor before the previous call can be retired.
// The session ledger is shared with prompt accounting. Caller holds lmu.
func (r *Relay) enqueueBack(id string, l ledger.Session, c route.Call, at int64, restart bool) bool {
	b := &ledger.Back{Channel: c.Channel, Seq: c.Seq, Input: r.firstInput(c), Turn: c.Turn,
		ResumeInput: session.NewInputID(), At: at, Restart: restart}
	return r.saveBack(id, l, b)
}

func (r *Relay) saveBack(id string, l ledger.Session, b *ledger.Back) bool {
	b.Task = taskRoot(l, b.Input)
	if r.stoppedBack(id, l, *b) {
		return true
	}
	if b.Received && slices.Contains(l.Tasks[b.Task].Inputs, b.ResumeInput) {
		return true
	}
	link := &l.Back
	for *link != nil {
		old := **link
		if old.Grant == b.Grant && old.Terminal == b.Terminal && old.TermStarted == b.TermStarted && old.Input == b.Input && old.Channel == b.Channel && old.Turn == b.Turn {
			if b.Restart || b.Grant != "" || b.Terminal != "" {
				return true
			}
			b.ResumeInput, b.Next = old.ResumeInput, old.Next
			break
		}
		*link = &old
		link = &old.Next
	}
	*link = b
	l.Back = orderBack(l.Back)
	if err := r.ledger.PutSessionLedger(id, l); err != nil {
		r.logf("relay: recording continuation of %s: %v", id, err)
		return false
	}
	r.scheduleBack(id, l.Back)
	return true
}

func (r *Relay) continuationLedger(id string) ledger.Session {
	l, had := r.ledger.SessionLedger(id)
	if !had {
		if f, ok := r.facts.Session(id); ok {
			l = snapshot(f, ledger.Session{
				BaseSystem: assemble.SystemHash(f.Self), BasePersona: f.Self.RoleHash(),
				ToldUpdate: assemble.UpdateHash(f.Self),
			})
		}
	}
	return l
}

// GrantResolved queues a decision notice, without replaying the approved action.
func (r *Relay) GrantResolved(n api.Need, outcome string) bool {
	r.lmu.Lock()
	defer r.lmu.Unlock()
	if n.GrantTurn == "" || r.GrantCanResume == nil || !r.GrantCanResume(n.Session, n.GrantTurn, n.ID, outcome) {
		return true
	}
	return r.queueApproval(n, outcome)
}

// RestoreApproval queues a stored outcome or expiry without recreating the card.
func (r *Relay) RestoreApproval(n api.Need, outcome string) bool {
	r.lmu.Lock()
	defer r.lmu.Unlock()
	return r.queueApproval(n, outcome)
}

func (r *Relay) queueApproval(n api.Need, outcome string) bool {
	c, ok := r.st.InputCall(n.Session, n.GrantInput)
	if !ok || !r.ownsBackCall(c) || n.GrantTurn == "" {
		return true
	}
	kind := cmp.Or(n.Kind, api.NeedComputerGrant)
	resume := cmp.Or(n.ResumeID, session.NewInputID())
	grant := n.ID
	if kind != api.NeedComputerGrant {
		grant = resume
	}
	var credential string
	if kind == api.NeedSecretSet && outcome == "allowed" && secrets.ValidName(n.Name) {
		credential = n.Name
	}
	l := r.continuationLedger(n.Session)
	return r.saveBack(n.Session, l, &ledger.Back{
		Grant: grant, GrantOutcome: outcome, ApprovalKind: string(kind), Credential: credential,
		Computer: n.Computer, GrantShell: n.Shell, GrantPath: n.Path, Ir: c.Ir,
		Input: c.Input, Turn: n.GrantTurn, Channel: c.Channel, Seq: c.Seq, ResumeInput: resume,
	})
}

func (r *Relay) ownsBackCall(c route.Call) bool {
	return c.Seq > 0 && (c.Ir == "" && r.log.In(c.Channel, c.Session) || c.Ir != "" && r.ReturnResult != nil)
}

// WaitTerminal keeps the source call and terminal ID when ir sh returns
// a still-running command. A retry reads its status without executing it again.
func (r *Relay) WaitTerminal(c route.Call, terminal string, started int64) {
	if r.TermEvent == nil || c.Turn == "" || !r.ownsBackCall(c) {
		return
	}
	r.lmu.Lock()
	defer r.lmu.Unlock()
	if r.route.Now(c.Session) != c.Turn {
		return
	}
	input := r.firstInput(c)
	if first, ok := r.st.InputCall(c.Session, input); ok && first.Channel == c.Channel {
		c.Seq = first.Seq
	}
	l := r.continuationLedger(c.Session)
	r.saveBack(c.Session, l, &ledger.Back{
		Terminal: terminal, TermStarted: started, Input: input, Turn: c.Turn, Ir: c.Ir, Channel: c.Channel, Seq: c.Seq,
		ResumeInput: session.NewInputID(),
	})
}

func (r *Relay) waitingContinuation(id, turn string) bool {
	if turn == "" {
		return false
	}
	r.lmu.Lock()
	defer r.lmu.Unlock()
	l, _ := r.ledger.SessionLedger(id)
	waiting := false
	for b := l.Back; b != nil; b = b.Next {
		if b.Turn != turn {
			continue
		}
		if b.Terminal != "" && b.Ir == "" {
			r.host.GoesOn(id, b.Channel)
			return true
		}
		waiting = waiting || b.Grant != "" || b.Terminal != ""
	}
	return waiting || r.HasGrant != nil && r.HasGrant(id, turn)
}

// CancelContinuations retires a turn's requests, or all waiting requests on an explicit idle stop.
func (r *Relay) CancelContinuations(id, turn string) {
	r.lmu.Lock()
	defer r.lmu.Unlock()
	l, _ := r.ledger.SessionLedger(id)
	var ch, root string
	var seq int64
	if turn != "" {
		if calls, err := r.st.TurnCalls(id, turn); err == nil && len(calls) > 0 {
			ch, seq = calls[0].Channel, calls[0].Seq
			root = taskRoot(l, calls[0].Input)
		}
	}
	changed := false
	if turn == "" {
		l.StoppedAt = time.Now().UnixMilli()
		changed = true
	} else if root != "" {
		_, known := l.Tasks[root]
		_, remote := r.host.Far(id)
		if known || remote {
			if l.Tasks == nil {
				l.Tasks = make(map[string]ledger.ContinuationTask)
			}
			task := l.Tasks[root]
			task.Closed = true
			l.Tasks[root] = task
			changed = true
		}
	}
	if r.EndGrants != nil {
		r.EndGrants(id, turn, ch, seq)
	}
	link := &l.Back
	terminal := false
	for *link != nil {
		b := **link
		if turn == "" || b.Turn == turn || root != "" && b.Task == root || seq > 0 && b.Seq == seq && b.Channel == ch {
			changed = true
			terminal = terminal || b.Terminal != ""
			*link = b.Next
			continue
		}
		*link = &b
		link = &b.Next
	}
	if changed {
		r.pruneTaskLedger(id, l)
		r.putLedger(id, l)
		r.scheduleBack(id, l.Back)
		if terminal {
			r.afterTerminal(id, l.Back)
		}
	}
}

func (r *Relay) showWaitingTerminal(id string, back *ledger.Back) bool {
	for b := back; b != nil; b = b.Next {
		if b.Terminal != "" && b.Ir == "" && r.log.In(b.Channel, id) {
			r.host.GoesOn(id, b.Channel)
			return true
		}
	}
	return false
}

func (r *Relay) afterTerminal(id string, back *ledger.Back) {
	if !r.showWaitingTerminal(id, back) && !r.showBackground(id) {
		r.host.GoesOn(id, "")
	}
}

func (r *Relay) advanceBack(id string, l ledger.Session) bool {
	terminal := l.Back.Terminal != ""
	l.Back = l.Back.Next
	if err := r.ledger.PutSessionLedger(id, l); err != nil {
		r.logf("relay: recording receipt for %s: %v", id, err)
		r.retryBack(id)
		return false
	}
	r.scheduleBack(id, l.Back)
	if terminal {
		r.afterTerminal(id, l.Back)
	}
	return true
}

// WaitBacks restores scheduled continuations and their terminal activity at startup.
func (r *Relay) WaitBacks() {
	for _, id := range r.ledger.Backs() {
		r.lmu.Lock()
		if l, ok := r.ledger.SessionLedger(id); ok && l.Back != nil {
			r.showWaitingTerminal(id, l.Back)
			r.scheduleBack(id, l.Back)
		}
		r.lmu.Unlock()
	}
}

func backDue(b ledger.Back) int64 {
	if b.CheckAt != 0 {
		return b.CheckAt
	}
	if b.At != 0 {
		return b.At + QuotaMargin.Milliseconds()
	}
	return 0
}

// orderBack orders runnable work before any later quota or device check.
func orderBack(head *ledger.Back) *ledger.Back {
	var backs []ledger.Back
	for b := head; b != nil; b = b.Next {
		backs = append(backs, *b)
	}
	slices.SortStableFunc(backs, func(a, b ledger.Back) int {
		return cmp.Compare(backDue(a), backDue(b))
	})
	head = nil
	for i := len(backs) - 1; i >= 0; i-- {
		backs[i].Next, head = head, &backs[i]
	}
	return head
}

func (r *Relay) scheduleBack(id string, back *ledger.Back) {
	if back == nil {
		r.backs.stop(id)
		return
	}
	r.waitBack(id, backDue(*back))
}

// waitBack has session id woken at at (ms), now when zero.
func (r *Relay) waitBack(id string, at int64) {
	b := &r.backs
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return
	}
	if t := b.of[id]; t != nil {
		t.Stop()
	}
	if b.of == nil {
		b.of = map[string]*time.Timer{}
	}
	delay := time.Until(time.UnixMilli(at))
	if at == 0 {
		delay = 0
	}
	var timer *time.Timer
	timer = time.AfterFunc(delay, func() {
		b.mu.Lock()
		current := !b.closed && b.of[id] == timer
		if current {
			delete(b.of, id)
		}
		b.mu.Unlock()
		if current {
			r.quotaBack(id)
		}
	})
	b.of[id] = timer
}

func (b *backs) stop(id string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if t := b.of[id]; t != nil {
		t.Stop()
		delete(b.of, id)
	}
}

func (b *backs) close() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.closed = true
	for _, t := range b.of {
		t.Stop()
	}
	b.of = nil
}

// backAgain: how soon a session still in the turn its quota refused is asked again.
const backAgain = 2 * time.Second

func (r *Relay) retryBack(id string) {
	r.waitBack(id, time.Now().Add(backAgain).UnixMilli())
}

// Serialize retries with ordinary delivery. Never hold lmu across SendAs:
// the agent may synchronously report new quota information.
func (r *Relay) quotaBack(id string) {
	r.lmu.Lock()
	l, ok := r.ledger.SessionLedger(id)
	if !ok || l.Back == nil {
		r.lmu.Unlock()
		return
	}
	b := *l.Back
	if r.stoppedBack(id, l, b) {
		r.advanceBack(id, l)
		r.lmu.Unlock()
		return
	}
	if due := backDue(b); due > time.Now().UnixMilli() {
		r.waitBack(id, due)
		r.lmu.Unlock()
		return
	}
	if b.ResumeInput == "" {
		b.ResumeInput = session.NewInputID()
		l.Back = &b
		if err := r.ledger.PutSessionLedger(id, l); err != nil {
			r.logf("relay: keeping retry of %s: %v", id, err)
			r.retryBack(id)
			r.lmu.Unlock()
			return
		}
	}
	r.lmu.Unlock()
	eligible := r.log.In(b.Channel, id)
	if b.Ir != "" {
		c, found := r.st.InputCall(id, b.Input)
		eligible = found && c.Ir == b.Ir && r.ownsBackCall(c)
	}
	if eligible && b.Ir == "" && (b.Grant != "" || b.Terminal != "") {
		_, eligible = r.log.Get(b.Channel, b.Seq)
	}
	sid, _, accepted := r.st.InputOf(b.ResumeInput)
	if !b.Received && b.ApprovalKind == string(api.NeedSecretUse) && b.GrantOutcome == "allowed" &&
		(r.GrantCanResume == nil || !r.GrantCanResume(id, b.Turn, b.Grant, "allowed")) {
		b.GrantOutcome = "expired" // the approval belonged to a previous process
	}
	if !(accepted && sid == id) && eligible && !b.Received && b.GrantOutcome != "timed_out" {
		var waiting, unreachable bool
		switch {
		case b.Grant != "" && (b.ApprovalKind == "" || b.ApprovalKind == string(api.NeedComputerGrant)):
			eligible = r.GrantEvent != nil
			if eligible && cmp.Or(b.GrantOutcome, "allowed") == "allowed" {
				eligible = r.MayResumeGrant != nil
				if eligible {
					eligible, unreachable = r.MayResumeGrant(id, b)
					waiting = unreachable
				}
			}
		case b.Terminal != "" && b.GrantOutcome != "exited":
			eligible = r.CheckTerminal != nil && r.TermEvent != nil
			if eligible {
				state := r.CheckTerminal(id, b)
				eligible = state == TerminalExited
				unreachable = state == TerminalUnreachable
				waiting = unreachable || state == TerminalRunning
			}
		}
		if waiting {
			r.deferBack(id, b.ResumeInput, unreachable)
			return
		}
	}
	defer r.Chain.lock(id)()
	sid, _, accepted = r.st.InputOf(b.ResumeInput)
	if !(accepted && sid == id) && eligible {
		if b.Terminal != "" && b.GrantOutcome == "" {
			if !r.keepTerminalExit(id, b.ResumeInput) {
				return
			}
			b.GrantOutcome = "exited"
		}
		if b.Ir != "" {
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			result := ContinuationResult{Session: id, Input: b.Input, ID: b.ResumeInput,
				Kind: cmp.Or(b.ApprovalKind, string(api.NeedComputerGrant)), Outcome: cmp.Or(b.GrantOutcome, "allowed"), Credential: b.Credential}
			if b.Terminal != "" {
				result.Kind, result.Outcome, result.Terminal = TerminalContinuation, cmp.Or(b.GrantOutcome, "exited"), b.Terminal
			}
			if !r.ReturnResult(ctx, b.Ir, result) {
				r.deferBackReturn(id, b.ResumeInput)
				return
			}
		} else if r.CanContinue == nil || r.CanContinue(id, b) {
			if b.GrantOutcome != "timed_out" {
				st, err := r.ss.State(id)
				if err != nil || st.Offline || busy(st.Status) || len(st.Asks) > 0 {
					r.retryBack(id)
					return
				}
			}
			send, limitReached := r.reserveBack(id, b)
			if limitReached {
				r.out.Failed([]string{b.Channel}, id, "Automatic continuation stopped after too many retries. Check the task status before continuing.", "")
			}
			if !send {
				return
			}

			if b.GrantOutcome == "timed_out" {
				r.out.Failed([]string{b.Channel}, id, fmt.Sprintf("Timed out checking terminal %s. Exit status unknown.", b.Terminal), "")
			} else {
				name := cmp.Or(r.host.ChannelName(b.Channel), b.Channel)
				ev := assemble.QuotaBack(name)
				switch {
				case b.Terminal != "":
					ev = r.TermEvent(b.Terminal, name)
				case b.Grant != "" && !b.Received && (b.ApprovalKind == "" || b.ApprovalKind == string(api.NeedComputerGrant)):
					ev = r.GrantEvent(b.Computer, name, cmp.Or(b.GrantOutcome, "allowed"))
				case b.Credential != "" && r.CredentialEvent != nil:
					ev = r.CredentialEvent(b.Credential, b.Executor, name)
				case b.Grant != "" && r.ApprovalEvent != nil:
					ev = r.ApprovalEvent(api.NeedKind(b.ApprovalKind), name, b.GrantOutcome)
				case b.Restart:
					ev = assemble.Resumed(name)
				}
				ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
				defer cancel()
				c := route.Call{Channel: b.Channel, Seq: b.Seq, Input: b.ResumeInput}
				if err := r.tellLocked(ctx, id, &c, b.Input, b.Turn, false, ev); err != nil {
					r.logf("relay: channel %s: resuming %s: %v", b.Channel, id, err)
					r.retryBack(id)
					return
				}
			}
		}
	}
	r.lmu.Lock()
	defer r.lmu.Unlock()
	if cur, ok := r.ledger.SessionLedger(id); ok && cur.Back != nil && cur.Back.ResumeInput == b.ResumeInput {
		r.advanceBack(id, cur)
	}
}

// Limit a continuous outage to the usual lifetime of an exited terminal's screen.
const backOfflineLimit = 10 * time.Minute

// Let another continuation run while its executor is busy or unreachable.
func (r *Relay) deferBack(id, input string, unreachable bool) {
	r.lmu.Lock()
	l, _ := r.ledger.SessionLedger(id)
	if l.Back == nil || l.Back.ResumeInput != input {
		r.lmu.Unlock()
		return
	}
	b := *l.Back
	now := time.Now()
	if unreachable {
		if b.OfflineSince == 0 {
			b.OfflineSince = now.UnixMilli()
		}
		if now.UnixMilli()-b.OfflineSince >= backOfflineLimit.Milliseconds() {
			if b.Ir != "" {
				b.GrantOutcome = "timed_out"
				if b.Terminal == "" {
					b.GrantOutcome = "failed"
				}
				b.CheckAt, b.OfflineSince, b.Attempts = 0, 0, 0
				l.Back = orderBack(&b)
				r.putLedger(id, l)
				r.scheduleBack(id, l.Back)
				r.lmu.Unlock()
				return
			}
			retired := r.advanceBack(id, l)
			r.lmu.Unlock()
			if retired && r.log.In(b.Channel, id) {
				var text string
				if b.Terminal != "" {
					text = fmt.Sprintf("Timed out checking terminal %s. Exit status unknown.", b.Terminal)
				} else {
					name := cmp.Or(r.host.EndpointName(b.Computer), b.Computer)
					text = fmt.Sprintf("Timed out checking access to %s after approval.", name)
				}
				r.out.Failed([]string{b.Channel}, id, text, "")
			}
			return
		}
	} else {
		b.OfflineSince = 0
	}

	var deadline int64
	if b.OfflineSince != 0 {
		deadline = b.OfflineSince + backOfflineLimit.Milliseconds()
	}
	r.rescheduleBack(id, l, b, now, deadline)
	r.lmu.Unlock()
}

// The channel host has its own delivery deadline, starting with the first failed return.
func (r *Relay) deferBackReturn(id, input string) {
	r.lmu.Lock()
	defer r.lmu.Unlock()
	l, _ := r.ledger.SessionLedger(id)
	if l.Back == nil || l.Back.ResumeInput != input {
		return
	}
	b := *l.Back
	now := time.Now()
	if b.ReturnOfflineSince == 0 {
		b.ReturnOfflineSince = now.UnixMilli()
		b.Attempts = 0
	}
	b.OfflineSince = 0
	deadline := b.ReturnOfflineSince + backOfflineLimit.Milliseconds()
	if now.UnixMilli() >= deadline {
		if r.advanceBack(id, l) {
			r.logf("relay: timed out returning continuation of %s to link %s", id, b.Ir)
		}
		return
	}
	r.rescheduleBack(id, l, b, now, deadline)
}

// Caller holds lmu. Keep retries ordered so other due continuations can run.
func (r *Relay) rescheduleBack(id string, l ledger.Session, b ledger.Back, now time.Time, deadline int64) {
	delays := [...]time.Duration{2 * time.Second, 5 * time.Second, 15 * time.Second}
	b.Attempts = min(b.Attempts, len(delays)-1)
	b.CheckAt = now.Add(delays[b.Attempts]).UnixMilli()
	if deadline != 0 {
		b.CheckAt = min(b.CheckAt, deadline)
	}
	b.Attempts++
	l.Back = orderBack(&b)
	r.putLedger(id, l)
	r.scheduleBack(id, l.Back)
}

// busy: an agent of status s is at work (or one needs it): no wake-up of Iridium's goes in.
func busy(s api.Status) bool {
	return slices.Contains([]api.Status{api.StatusRunning, api.StatusCompacting, api.StatusStarting, api.StatusWaiting}, s)
}

// cutShort: the turn of session id that took call c was cut short by Iridium's restart: its
// process is gone, and its record since c has neither its words nor an end of its own (a stop, an
// API's error).
func (r *Relay) cutShort(id string, c route.Call) bool {
	st, err := r.ss.State(id)
	if err != nil || st.Live || busy(st.Status) || st.Status == api.StatusError {
		return false
	}
	p, err := r.ss.Messages(id, -1, c.Line, api.RecordView{})
	if err != nil {
		return false
	}
	for i := len(p.Blocks) - 1; i >= 0; i-- {
		b := p.Blocks[i]
		switch {
		case b.Kind == api.BlockKindSystem && (b.Event == api.SystemEventInterrupted || b.Event == api.SystemEventAPIError):
			return false
		case b.Kind == api.BlockKindSystem:
			continue
		}
		return true
	}
	return true
}

// callerOf uses only the interrupted call's source. A subsequent input
// may belong to an unrelated person.
func (r *Relay) callerOf(id string, c route.Call, after string, origin *gate.Identity) session.Call {
	call := session.Call{Channel: c.Channel, Seq: c.Seq, From: FromIridium}
	terminal, login, tag, ok := "", "", "", false
	if after != "" {
		terminal, login, tag, ok = r.st.Source(after)
	}

	if !ok || iridiums(terminal) {
		if origin != nil {
			return r.host.CallBy(call, origin)
		}
		if p := r.st.Payer(after); after != "" && p != "" {
			call.Who = p
			return call
		}
		p := r.payerOf(id, nil)
		return r.host.CallBy(call, &p)
	}
	if tag == terminal {
		tag = "" // none of its own (store.Source gives the terminal in its place)
	}
	call.From = session.FromLogin(terminal, login, tag)
	if origin != nil {
		return r.host.CallBy(call, origin)
	}
	return r.host.CallBy(call, &gate.Identity{App: terminal, Login: login})
}

func (r *Relay) putLedger(id string, l ledger.Session) {
	if err := r.ledger.PutSessionLedger(id, l); err != nil {
		r.logf("relay: keeping the ledger of %s: %v", id, err)
	}
}
