package server

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/folder"
	"github.com/kumoSleeping/iridium/internal/place"
)

// Exercise the same multipart copy from the channel node and from its hosted agent.
// Only the initiator is on the remote host's member list.
func TestTurnLinkCopy(t *testing.T) {
	for _, setup := range []string{"direct", "via-channel"} {
		for _, dir := range []string{"read", "write"} {
			t.Run(setup+"/"+dir, func(t *testing.T) {
				t.Parallel()
				var b, worker *live
				var id, ch, first, second string
				if setup == "direct" {
					b = start(t)
					ch = b.create(200, "web", api.NewSession{Cwd: atHost(b.work), Agent: api.AgentClaude})
					worker, id, first, second = b, b.agentOf(ch), b.addPanel("first"), b.addPanel("second")
				} else {
					r := newFarRig(t)
					waitFarBack(t, r)
					worker, b, id, ch, first, second = r.a, r.b, r.far, r.ch, r.kumo, r.other
				}
				c := start(t)
				if err := c.s.st.Keep(serverNameKey, "Charlie"); err != nil {
					t.Fatal(err)
				}
				pairNamed(t, c, b, "Bravo", "west")
				link, _ := c.s.links.Of(b.s.self)
				f, h := b.s.personID(first), b.s.personID(second)
				c.want(200, "socket", "PUT", grantPath("link:"+link, h), api.MachineGrant{All: true}, nil)
				c.want(200, "socket", "PUT", grantPath("link:"+link, f), api.MachineGrant{Admin: true, Bash: true}, nil)
				waitLinkGrant(t, b, first, c.s.self)
				b.speakTo(first, ch, id, "copy BUSY")
				states := b.watchTurn(id)
				wantRunningHolders(t, states, f)
				b.speakTo(second, ch, id, "check other work")
				wantRunningHolders(t, states, f, h)
				checkRoster(t, worker, id, f, h)
				here, there := place.At("", worker.s.ownName()), place.At("", b.s.nodeName(c.s.self))
				from, to, srcDir, dstDir := there, here, c.work, worker.work
				if dir == "write" {
					from, to, srcDir, dstDir = to, from, dstDir, srcDir
				}
				src, dst := filepath.Join(srcDir, "source.bin"), filepath.Join(dstDir, "result.bin")
				if err := os.WriteFile(src, make([]byte, folder.FarPiece*2+91), 0600); err != nil {
					t.Fatal(err)
				}
				pause, resume := make(chan int64, 1), make(chan struct{})
				release := sync.OnceFunc(func() { close(resume) })
				defer release()
				var once sync.Once
				worker.s.copies.Piece = func(done int64) {
					if done >= folder.FarPiece {
						once.Do(func() { pause <- done; <-resume })
					}
				}
				finished := make(chan string, 1)
				go func() {
					var raw string
					worker.do("agent-in:"+id, "POST", "/v1/internal/files/copy", api.Copy{From: place.Join(from, src), To: place.Join(to, dst)}, &raw)
					finished <- raw
				}()
				select {
				case n := <-pause:
					t.Logf("paused at %d bytes", n)
				case raw := <-finished:
					t.Fatalf("copy did not reach first chunk: %s", raw)
				case <-time.After(15 * time.Second):
					t.Fatal("no first chunk")
				}
				b.withdraw(first, id, true, false)
				wantRunningHolders(t, states, h)
				checkRoster(t, worker, id, h)
				release()
				select {
				case raw := <-finished:
					var last api.CopyProgress
					lines := strings.Split(strings.TrimSpace(raw), "\n")
					if err := json.Unmarshal([]byte(lines[len(lines)-1]), &last); err != nil || last.Error == "" {
						t.Errorf("expected cancellation: %s", raw)
					} else {
						t.Logf("copy halted: %s", last.Error)
					}
				case <-time.After(15 * time.Second):
					t.Fatal("copy did not finish")
				}
				if _, err := os.Stat(dst); !errors.Is(err, os.ErrNotExist) {
					t.Errorf("destination after cancellation: %v", err)
				}
				if parts, err := filepath.Glob(filepath.Join(dstDir, ".result.bin.*.part")); err != nil || len(parts) > 0 {
					t.Errorf("partial files: %v %v", parts, err)
				}
			})
		}
	}
}
