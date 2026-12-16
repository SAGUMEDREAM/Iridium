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

// GrantResolved queues a wakeup only. Never replay the original file write
// or command. The decision is not the authority for the new turn.
func (r *Relay) GrantResolved(n api.Need, outcome string) {
	id := n.Session
	r.lmu.Lock()
	defer r.lmu.Unlock()
	if r.GrantEvent == nil || n.GrantTurn == "" || r.GrantCanResume == nil || !r.GrantCanResume(id, n.GrantTurn, n.ID, outcome) {
		return
	}
	c, ok := r.st.InputCall(id, n.GrantInput)
	if !ok || c.Ir != "" || c.Seq <= 0 || !r.log.In(c.Channel, id) {
		return
	}
	l := r.continuationLedger(id)
	r.saveBack(id, l, &ledger.Back{
		Grant: n.ID, GrantOutcome: outcome, Computer: n.Computer, GrantShell: n.Shell, GrantPath: n.Path,
		Input: c.Input, Turn: n.GrantTurn, Channel: c.Channel, Seq: c.Seq, ResumeInput: session.NewInputID(),
	})
}

// WaitTerminal keeps the source call and terminal ID when ir sh returns
// a still-running command. A retry reads its status without executing it again.
func (r *Relay) WaitTerminal(c route.Call, terminal string, started int64) {
	if r.TermEvent == nil || c.Ir != "" || c.Seq <= 0 || c.Turn == "" || !r.log.In(c.Channel, c.Session) {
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
		Terminal: terminal, TermStarted: started, Input: input, Turn: c.Turn, Channel: c.Channel, Seq: c.Seq,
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
		if b.Terminal != "" {
			r.host.GoesOn(id, b.Channel)
			return true
		}
		waiting = waiting || b.Grant != ""
	}
	return waiting || r.HasGrant != nil && r.HasGrant(id, turn)
}

// CancelContinuations retires a turn's requests, or all waiting requests on an explicit idle stop.
func (r *Relay) CancelContinuations(id, turn string) {
	r.lmu.Lock()
	defer r.lmu.Unlock()
	l, _ := r.ledger.SessionLedger(id)
	var ch string
	var seq int64
	if turn != "" {
		if calls, err := r.st.TurnCalls(id, turn); err == nil && len(calls) > 0 {
			ch, seq = calls[0].Channel, calls[0].Seq
		}
	}
	if r.EndGrants != nil {
		r.EndGrants(id, turn, ch, seq)
	}
	link := &l.Back
	changed, terminal := false, false
	for *link != nil {
		b := **link
		if turn == "" || b.Turn == turn || seq > 0 && b.Seq == seq && b.Channel == ch {
			changed = true
			terminal = terminal || b.Terminal != ""
			*link = b.Next
			continue
		}
		*link = &b
		link = &b.Next
	}
	if changed {
		r.putLedger(id, l)
		r.scheduleBack(id, l.Back)
		if terminal {
			r.afterTerminal(id, l.Back)
		}
	}
}

func (r *Relay) showWaitingTerminal(id string, back *ledger.Back) bool {
	for b := back; b != nil; b = b.Next {
		if b.Terminal != "" && r.log.In(b.Channel, id) {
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
			l.Back = orderBack(l.Back)
			r.putLedger(id, l)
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
	if eligible && (b.Grant != "" || b.Terminal != "") {
		_, eligible = r.log.Get(b.Channel, b.Seq)
	}
	sid, _, accepted := r.st.InputOf(b.ResumeInput)
	if !(accepted && sid == id) && eligible {
		var waiting, unreachable bool
		switch {
		case b.Grant != "":
			eligible = r.GrantEvent != nil
			if eligible && cmp.Or(b.GrantOutcome, "allowed") == "allowed" {
				eligible = r.MayResumeGrant != nil
				if eligible {
					eligible, unreachable = r.MayResumeGrant(id, b)
					waiting = unreachable
				}
			}
		case b.Terminal != "":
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
	// An acknowledged input survives a crash before the ledger is cleared.
	sid, _, accepted = r.st.InputOf(b.ResumeInput)
	if !(accepted && sid == id) && eligible {
		st, err := r.ss.State(id)
		if err != nil || st.Offline || busy(st.Status) || len(st.Asks) > 0 {
			r.retryBack(id)
			return
		}
		name := cmp.Or(r.host.ChannelName(b.Channel), b.Channel)
		ev := assemble.QuotaBack(name)
		if b.Grant != "" {
			ev = r.GrantEvent(b.Computer, name, cmp.Or(b.GrantOutcome, "allowed"))
		} else if b.Terminal != "" {
			ev = r.TermEvent(b.Terminal, name)
		} else if b.Restart {
			ev = assemble.Resumed(name)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		r.lmu.Lock()
		current, _ := r.ledger.SessionLedger(id)
		stillWaiting := current.Back != nil && current.Back.ResumeInput == b.ResumeInput
		r.lmu.Unlock()
		if !stillWaiting {
			return
		}
		c := route.Call{Channel: b.Channel, Seq: b.Seq, Input: b.ResumeInput}
		if err := r.tellLocked(ctx, id, &c, b.Input, b.Turn, false, ev); err != nil {
			r.logf("relay: channel %s: resuming %s: %v", b.Channel, id, err)
			r.retryBack(id)
			return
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

	delays := [...]time.Duration{2 * time.Second, 5 * time.Second, 15 * time.Second}
	b.Attempts = min(b.Attempts, len(delays)-1)
	b.CheckAt = now.Add(delays[b.Attempts]).UnixMilli()
	if b.OfflineSince != 0 {
		b.CheckAt = min(b.CheckAt, b.OfflineSince+backOfflineLimit.Milliseconds())
	}
	b.Attempts++
	l.Back = orderBack(&b)
	r.putLedger(id, l)
	r.scheduleBack(id, l.Back)
	r.lmu.Unlock()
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
