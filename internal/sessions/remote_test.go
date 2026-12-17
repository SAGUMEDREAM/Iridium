package sessions

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"
	"testing/synctest"
	"time"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/ctx/assemble"
	"github.com/kumoSleeping/iridium/internal/session"
)

// reconnectWire lets a test stop an attachment just before it writes its hello.
type reconnectWire struct {
	*pipe
	hello   <-chan struct{}
	readErr error
}

func (w reconnectWire) Write(ctx context.Context, m Msg) error {
	if m.Hello != nil && w.hello != nil {
		select {
		case <-w.hello:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return w.pipe.Write(ctx, m)
}

func (w reconnectWire) Read(ctx context.Context) (Msg, error) {
	m, err := w.pipe.Read(ctx)
	if w.readErr != nil && errors.Is(err, errClosed) {
		return m, w.readErr
	}
	return m, err
}

func attachForDelivery(t *testing.T, ctx context.Context, r *Remote, wire int, hello <-chan struct{}, readErr error) (*pipe, chan struct{}, <-chan error) {
	t.Helper()
	a, b := pipes()
	a.out <- Msg{Hello: &Hello{Wire: wire, Node: nodeA, Methods: []string{"SendAs", "SendIfRunning", "UploadPart", "End"}}}
	done := make(chan error, 1)
	go func() { done <- r.Attach(ctx, &reconnectWire{pipe: b, hello: hello, readErr: readErr}) }()
	synctest.Wait()
	return a, b.gone, done
}

func noDeliveryYet(t *testing.T, result <-chan error) {
	t.Helper()
	synctest.Wait()
	select {
	case err := <-result:
		t.Fatalf("delivery returned before reconnect: %v", err)
	default:
	}
}

func TestDeliveryDuringReconnect(t *testing.T) {
	for _, tc := range []struct {
		method string
		args   []any
		reply  []any
		send   func(context.Context, *Remote) error
	}{
		{
			method: "SendAs", args: []any{"s1", "input", "hello"}, reply: []any{"input", true},
			send: func(ctx context.Context, r *Remote) error {
				input, queued, err := r.SendAs(ctx, "s1", "input", "hello", session.Call{}, false)
				if err == nil && (input != "input" || !queued) {
					return fmt.Errorf("SendAs result = %q, queued %v", input, queued)
				}
				return err
			},
		},
		{
			method: "SendIfRunning", args: []any{"s1", "input"}, reply: []any{true},
			send: func(ctx context.Context, r *Remote) error {
				ok, err := r.SendIfRunning(ctx, "s1", "input", assemble.Injection{})
				if err == nil && !ok {
					return errors.New("running agent did not take the injection")
				}
				return err
			},
		},
		{
			method: "UploadPart", args: []any{"s1", "", "image.png", int64(3), int64(0), []byte("png"), "sum"},
			reply: []any{api.Upload{ID: "upload", Session: "s1", Name: "image.png", Received: 3, Done: true}},
			send: func(ctx context.Context, r *Remote) error {
				u, err := r.UploadPart(ctx, "s1", "", "image.png", 3, 0, []byte("png"), "sum")
				if err == nil && (u.ID != "upload" || u.Received != 3 || !u.Done) {
					return fmt.Errorf("incomplete upload: %+v", u)
				}
				return err
			},
		},
	} {
		t.Run(tc.method, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
				defer cancel()
				r := NewRemote("peer")
				_, gone, done := attachForDelivery(t, ctx, r, WireNow, nil, nil)
				close(gone)
				<-done

				sent := make(chan error, 1)
				go func() { sent <- tc.send(ctx, r) }()
				noDeliveryYet(t, sent)
				<-time.After(38 * time.Second) // A peer adopting its running sessions during an update.

				allowHello := make(chan struct{})
				a, _, _ := attachForDelivery(t, ctx, r, WireNow, allowHello, nil)
				if m := <-a.in; m.Sub == nil {
					t.Fatalf("first frame: %+v", m)
				}
				noDeliveryYet(t, sent)
				if len(a.in) != 0 {
					t.Fatal("RPC sent before the new hello")
				}
				close(allowHello)
				if m := <-a.in; m.Hello == nil {
					t.Fatalf("frame before %s: %+v", tc.method, m)
				}
				m := <-a.in
				if m.M != tc.method || len(m.A) < len(tc.args) {
					t.Fatalf("delivery: %+v", m)
				}
				for i, arg := range tc.args {
					want, _ := json.Marshal(arg)
					if string(m.A[i]) != string(want) {
						t.Fatalf("%s arg %d = %s, want %s", m.M, i, m.A[i], want)
					}
				}
				var reply []json.RawMessage
				for _, value := range tc.reply {
					b, _ := json.Marshal(value)
					reply = append(reply, b)
				}
				a.out <- Msg{ID: m.ID, R: reply}
				if err := <-sent; err != nil {
					t.Fatal(err)
				}
				if len(a.in) != 0 {
					t.Fatal("delivery repeated")
				}
			})
		})
	}
}

// During a coordinated update the sender can come back before the peer.
// Only peers with an established Link may hold a new delivery for reconnect.
func TestDeliveryAcrossUpdate(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		old := NewRouter(new(fake))
		_, gone, done := attachForDelivery(t, ctx, old.Remote("peer"), WireNow, nil, nil)
		old.Remote("offline")
		deadlines := old.RestartDeadlines()
		close(gone)
		<-done

		next := NewRouter(new(fake))
		next.ResumeReconnect(deadlines)
		next.Put("s1", "peer")
		if _, _, err := next.Remote("offline").SendAs(ctx, "s2", "id", "work", session.Call{}, false); !errors.Is(err, ErrOffline) {
			t.Fatalf("unconnected peer: %v", err)
		}
		sent := make(chan error, 1)
		go func() {
			_, _, err := next.SendAs(ctx, "s1", "id", "work", session.Call{}, false)
			sent <- err
		}()
		noDeliveryYet(t, sent)
		a, _, _ := attachForDelivery(t, ctx, next.Remote("peer"), WireNow, nil, nil)
		<-a.in // Sub
		<-a.in // Hello
		m := <-a.in
		if m.M != "SendAs" {
			t.Fatalf("expected delivery after handshake, got %q", m.M)
		}
		a.out <- Msg{ID: m.ID, R: []json.RawMessage{json.RawMessage(`"id"`), json.RawMessage("false")}}
		if err := <-sent; err != nil || len(a.in) != 0 {
			t.Fatalf("delivery after restart: %v, extra frames: %d", err, len(a.in))
		}
	})
}

func TestSendAsReconnectBounds(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
		defer cancel()
		r := NewRemote("peer")
		send := func(ctx context.Context) error {
			_, _, err := r.SendAs(ctx, "s1", "input", "hello", session.Call{}, false)
			return err
		}
		check := func(ctx context.Context, want time.Duration, why error) {
			t.Helper()
			start := time.Now()
			err := send(ctx)
			if elapsed := time.Since(start); !errors.Is(err, why) || elapsed != want {
				t.Fatalf("SendAs = %v after %v, want %v after %v", err, elapsed, why, want)
			}
		}
		check(ctx, 0, ErrOffline)
		_, gone, done := attachForDelivery(t, ctx, r, WireNow, nil, nil)
		close(gone)
		<-done

		start := time.Now()
		if _, err := r.End("s1"); !errors.Is(err, ErrOffline) || time.Since(start) != 0 {
			t.Fatalf("read at disconnect: %v after %v", err, time.Since(start))
		}
		short, stop := context.WithTimeout(ctx, 2*time.Second)
		defer stop()
		check(short, 2*time.Second, context.DeadlineExceeded)
		canceled, stop := context.WithCancel(ctx)
		defer stop()
		sent := make(chan error, 1)
		go func() { sent <- send(canceled) }()
		noDeliveryYet(t, sent)
		stop()
		if err := <-sent; !errors.Is(err, context.Canceled) || time.Since(start) != 2*time.Second {
			t.Fatalf("pending delivery canceled: %v after %v", err, time.Since(start))
		}

		// A replacement stuck before its hello cannot extend the original deadline.
		attachForDelivery(t, ctx, r, WireNow, make(chan struct{}), nil)
		check(ctx, 58*time.Second, ErrOffline)
		check(ctx, 0, ErrOffline)
	})
}

func TestSendAsReconnectRefused(t *testing.T) {
	for _, tc := range []struct {
		name string
		why  error
	}{{"peer older", ErrPeerOld}, {"this node older", ErrHereOld}} {
		t.Run(tc.name, func(t *testing.T) {
			why := tc.why
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				r := NewRemote("peer")
				_, gone, done := attachForDelivery(t, ctx, r, WireNow, nil, nil)
				close(gone)
				<-done
				send := func() error {
					_, _, err := r.SendAs(ctx, "s1", "input", "hello", session.Call{}, false)
					return err
				}
				start := time.Now()
				if why == ErrPeerOld {
					sent := make(chan error, 1)
					go func() { sent <- send() }()
					noDeliveryYet(t, sent)
					_, _, done = attachForDelivery(t, ctx, r, 0, nil, nil)
					if err := <-done; !errors.Is(err, why) {
						t.Fatalf("handshake: %v", err)
					}
					if err := <-sent; !errors.Is(err, why) || !errors.Is(err, ErrOffline) {
						t.Fatalf("waiting SendAs = %v after refusal", err)
					}
				} else {
					_, gone, done = attachForDelivery(t, ctx, r, WireNow, nil, why)
					close(gone)
					if err := <-done; !errors.Is(err, why) {
						t.Fatalf("handshake: %v", err)
					}
				}
				if err := send(); !errors.Is(err, why) || !errors.Is(err, ErrOffline) || time.Since(start) != 0 {
					t.Fatalf("SendAs after refusal = %v after %v", err, time.Since(start))
				}
			})
		})
	}
}

func TestSendAsDoesNotReplay(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		r := NewRemote("peer")
		a, gone, done := attachForDelivery(t, ctx, r, WireNow, nil, nil)
		<-a.in // Sub
		<-a.in // Hello
		sent := make(chan error, 1)
		go func() {
			_, _, err := r.SendAs(ctx, "s1", "input", "hello", session.Call{}, false)
			sent <- err
		}()
		// The peer received the message but its reply did not make it back.
		if m := <-a.in; m.M != "SendAs" {
			t.Fatalf("received %+v, want SendAs", m)
		}
		close(gone)
		<-done
		before := time.Now()
		if err := <-sent; !errors.Is(err, ErrOffline) || time.Since(before) != 0 {
			t.Fatalf("SendAs after losing its reply = %v after %v", err, time.Since(before))
		}
		a, _, _ = attachForDelivery(t, ctx, r, WireNow, nil, nil)
		<-a.in // Sub
		<-a.in // Hello
		if len(a.in) != 0 {
			t.Fatal("SendAs replayed after reconnect")
		}
	})
}
