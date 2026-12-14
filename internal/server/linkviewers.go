package server

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"regexp"
	"strings"
	"sync/atomic"
	"time"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/hub"
	"github.com/kumoSleeping/iridium/internal/ident"
	"github.com/kumoSleeping/iridium/internal/satori"
)

var linkViewerKey = regexp.MustCompile(`^viewers:[0-9a-zA-Z_-]{1,128}/[0-9a-zA-Z_-]{1,128}$`)

// Run the same watch as a local page, including access changes and page counts.
// The login on the Link, never an ID from the request body, is the viewer.
func (s *Server) linkViewers(w http.ResponseWriter, r *http.Request) {
	c, ch := callerOf(r), r.PathValue("id")
	key := "viewers:" + ch
	if !s.isLinkCaller(c) || c.Login == "" || !ident.IsPerson(s.memberOf(c)) || !stateKey.MatchString(key) || !s.seesID(c, ch) {
		s.error(w, r, errNotShared)
		return
	}
	w.Header().Set("Content-Type", "application/x-ndjson")
	changes := make(chan satori.Watch, 1)
	changes <- satori.Watch{Keys: []string{key}}
	ctrl := http.NewResponseController(w)
	_ = s.watchStates(r.Context(), c, changes, func(kind string, data []byte) error {
		if kind != "state" {
			return nil
		}
		if _, err := w.Write(append(data, '\n')); err != nil {
			return err
		}
		return ctrl.Flush()
	})
}

type viewerStream struct {
	key    string
	cancel context.CancelFunc
	value  atomic.Value // JSON for this page only
}

func (s *Server) watchLinkViewers(ctx context.Context, c caller, key string, sub *hub.Sub) *viewerStream {
	app, ch, ok := s.remoteID(strings.TrimPrefix(key, "viewers:"))
	if !ok || s.linkc == nil || c.byAgent() || c.bare() || !(c.Web() || c.Host()) || s.readsShared(c, app) != nil {
		return nil
	}
	ctx, cancel := context.WithCancel(ctx)
	v := &viewerStream{key: key, cancel: cancel}
	v.value.Store([]byte("[]"))
	go func() {
		delay := time.Second
		for ctx.Err() == nil {
			id, linked := s.linkc.Of(app)
			if !linked || s.readsShared(c, app) != nil {
				return
			}
			as := s.linkLogin(c, app)
			resp, err := s.linkc.Fetch(ctx, id, "/v1/internal/channels/"+ch+"/viewers", nil, &as)
			if err == nil {
				if resp.StatusCode != http.StatusOK {
					resp.Body.Close()
					return
				}
				lines := bufio.NewScanner(resp.Body)
				lines.Buffer(nil, 4<<20)
				for lines.Scan() {
					var ev struct{ Value []api.Viewer }
					if json.Unmarshal(lines.Bytes(), &ev) != nil {
						break
					}
					for i, viewer := range ev.Value {
						if strings.HasPrefix(viewer.Member, s.self+"/") || !strings.HasPrefix(viewer.Avatar, "/") || strings.HasPrefix(viewer.Avatar, "//") {
							ev.Value[i].Avatar = ""
						} else {
							ev.Value[i].Avatar = nodeFaceURL(app, viewer.Avatar)
						}
					}
					raw, _ := json.Marshal(ev.Value)
					v.value.Store(raw)
					sub.Refresh(key)
					delay = time.Second
				}
				resp.Body.Close()
				v.value.Store([]byte("[]"))
				sub.Refresh(key)
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(delay):
				delay = min(2*delay, 15*time.Second)
			}
		}
	}()
	return v
}
