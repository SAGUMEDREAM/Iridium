package server

import (
	"bytes"
	"cmp"
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"image"
	"image/jpeg"
	"io"
	"net/http"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	cu "github.com/kumoSleeping/iridium/icu"
	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/place"
	"github.com/kumoSleeping/iridium/internal/store"
)

const (
	cuMaxActionsPerChannel = 24
	cuStreamKeepalive      = 15 * time.Second
	cuIdleBackoffTicks     = 4
)

type cuTierSpec struct {
	name           string
	maxWidth       int
	quality        int
	activeInterval time.Duration
	idleInterval   time.Duration
}

func cuTier(raw string) cuTierSpec {
	if strings.EqualFold(strings.TrimSpace(raw), "large") {
		return cuTierSpec{
			name:           "large",
			maxWidth:       1280,
			quality:        78,
			activeInterval: 650 * time.Millisecond,
			idleInterval:   1800 * time.Millisecond,
		}
	}
	return cuTierSpec{
		name:           "mini",
		maxWidth:       480,
		quality:        62,
		activeInterval: 950 * time.Millisecond,
		idleInterval:   2200 * time.Millisecond,
	}
}

// cuChannelRecord retains lightweight ICU action history and a compact JPEG
// preview snapshot for one channel so opening the mini-screen draws frame 0
// immediately without waiting for the first live capture round trip.
type cuChannelRecord struct {
	state      api.CULiveState
	cachedJPEG []byte
	cachedW    int
	cachedH    int
}

type cuStreamKey struct {
	windowID uint32
	tier     string
}

type cuEncodedPacket struct {
	seq      int64
	full     bool
	wire     []byte
	deltaErr bool
}

type cuStreamSub struct {
	mu       sync.Mutex
	pending  *cuEncodedPacket
	needFull bool
	lastSeq  int64
	notify   chan struct{}
}

func (sub *cuStreamSub) deliver(pkt *cuEncodedPacket) {
	sub.mu.Lock()
	if sub.pending != nil && !pkt.full {
		// Slow subscriber missed an intermediate delta: require a clean keyframe next.
		sub.needFull = true
		sub.mu.Unlock()
		return
	}
	sub.pending = pkt
	sub.lastSeq = pkt.seq
	if pkt.full {
		sub.needFull = false
	}
	sub.mu.Unlock()
	select {
	case sub.notify <- struct{}{}:
	default:
	}
}

func (sub *cuStreamSub) take() *cuEncodedPacket {
	sub.mu.Lock()
	pkt := sub.pending
	sub.pending = nil
	sub.mu.Unlock()
	return pkt
}

type cuStreamProducer struct {
	key     cuStreamKey
	spec    cuTierSpec
	host    string
	mu      sync.Mutex
	subs    map[*cuStreamSub]struct{}
	wake    chan struct{}
	stop    chan struct{}
	stopped bool
	last    *cuEncodedPacket // latest full keyframe for instant late-join delivery
}

// cuLive manages per-channel ICU activity state and single-producer fan-out
// live preview streams. Zero capture work runs when no viewer is subscribed.
type cuLive struct {
	mu        sync.Mutex
	channels  map[string]*cuChannelRecord
	producers map[cuStreamKey]*cuStreamProducer
}

func (l *cuLive) ensureInitLocked() {
	if l.channels == nil {
		l.channels = map[string]*cuChannelRecord{}
	}
	if l.producers == nil {
		l.producers = map[cuStreamKey]*cuStreamProducer{}
	}
}

func (l *cuLive) notifyAllProducers() {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, p := range l.producers {
		select {
		case p.wake <- struct{}{}:
		default:
		}
	}
}

func (l *cuLive) channelSnapshot(ch string) (api.CULiveState, []byte, int, int, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	rec := l.channels[ch]
	if rec == nil {
		return api.CULiveState{}, nil, 0, 0, false
	}
	st := rec.state
	st.Actions = slices.Clone(st.Actions)
	return st, slices.Clone(rec.cachedJPEG), rec.cachedW, rec.cachedH, true
}

// encodeCUPacket serializes one CUStreamHeader and its raw patch slices into the
// binary wire format: [uint32 big-endian headerLen][JSON header][raw patch bytes...].
func encodeCUPacket(hdr api.CUStreamHeader, patches ...cu.DeltaPatch) ([]byte, error) {
	if len(patches) > 0 {
		hdr.Patches = make([]api.CUStreamPatch, len(patches))
		total := 0
		for i, p := range patches {
			hdr.Patches[i] = api.CUStreamPatch{X: p.X, Y: p.Y, W: p.W, H: p.H, Len: len(p.Data)}
			total += len(p.Data)
		}
		hdr.Bytes = total
	}
	meta, err := json.Marshal(hdr)
	if err != nil {
		return nil, err
	}
	totalLen := 4 + len(meta) + hdr.Bytes
	buf := make([]byte, totalLen)
	binary.BigEndian.PutUint32(buf[:4], uint32(len(meta)))
	copy(buf[4:4+len(meta)], meta)
	off := 4 + len(meta)
	for _, p := range patches {
		copy(buf[off:off+len(p.Data)], p.Data)
		off += len(p.Data)
	}
	return buf, nil
}

func (h *cuHost) subscribe(hostName string, windowID uint32, spec cuTierSpec) (*cuStreamSub, func()) {
	sub := &cuStreamSub{
		needFull: true,
		notify:   make(chan struct{}, 1),
	}
	key := cuStreamKey{windowID: windowID, tier: spec.name}

	h.live.mu.Lock()
	h.live.ensureInitLocked()
	prod := h.live.producers[key]
	if prod == nil {
		prod = &cuStreamProducer{
			key:  key,
			spec: spec,
			host: hostName,
			subs: map[*cuStreamSub]struct{}{},
			wake: make(chan struct{}, 1),
			stop: make(chan struct{}),
		}
		h.live.producers[key] = prod
		go h.runStreamProducer(prod)
	}
	prod.mu.Lock()
	prod.subs[sub] = struct{}{}
	cachedFull := prod.last
	prod.mu.Unlock()
	h.live.mu.Unlock()

	if cachedFull != nil {
		sub.deliver(cachedFull)
	}
	// Wake producer promptly if it was sleeping in idle backoff so a new viewer sees fresh pixels.
	select {
	case prod.wake <- struct{}{}:
	default:
	}

	unsub := func() {
		h.live.mu.Lock()
		prod.mu.Lock()
		delete(prod.subs, sub)
		empty := len(prod.subs) == 0 && !prod.stopped
		if empty {
			prod.stopped = true
			close(prod.stop)
			if h.live.producers[key] == prod {
				delete(h.live.producers, key)
			}
		}
		prod.mu.Unlock()
		h.live.mu.Unlock()
	}
	return sub, unsub
}

func (h *cuHost) runStreamProducer(prod *cuStreamProducer) {
	open := h.open
	if open == nil {
		return
	}
	var backend cu.Backend
	closeBackend := func() {
		if closer, ok := backend.(io.Closer); ok {
			_ = closer.Close()
		}
		backend = nil
	}
	defer closeBackend()

	var (
		prevRGBA  *image.RGBA
		seq       int64
		idleTicks int
		lastEmit  time.Time
		interval  = prod.spec.activeInterval
	)
	timer := time.NewTimer(0)
	defer timer.Stop()

	for {
		select {
		case <-prod.stop:
			return
		case <-prod.wake:
			idleTicks = 0
			interval = prod.spec.activeInterval
		case <-timer.C:
		}

		// Yield immediately if an agent script is actively using the screen.
		if !h.mu.TryLock() {
			timer.Reset(180 * time.Millisecond)
			continue
		}

		if backend == nil {
			b, err := open()
			if err != nil {
				h.mu.Unlock()
				h.broadcastError(prod, &seq, err.Error())
				timer.Reset(2 * time.Second)
				continue
			}
			backend = b
		}

		capCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		rawImg, targetName, actualWinID, capErr := captureLiveTarget(capCtx, backend, prod.key.windowID)
		cancel()
		h.mu.Unlock()

		if capErr != nil {
			// Reset backend on capture failure so next tick can recover cleanly (e.g. VNC restart).
			closeBackend()
			h.broadcastError(prod, &seq, capErr.Error())
			timer.Reset(2 * time.Second)
			continue
		}

		currRGBA := cu.EncodePreviewRGBA(rawImg, prod.spec.maxWidth)
		anyNeedFull := prod.anySubscriberNeedsFull()
		delta, err := cu.EncodeDeltaFrame(prevRGBA, currRGBA, prod.spec.quality, prevRGBA == nil)
		if err != nil {
			timer.Reset(interval)
			continue
		}

		now := time.Now()
		if !delta.Changed {
			if anyNeedFull {
				full, ferr := cu.EncodeDeltaFrame(nil, currRGBA, prod.spec.quality, true)
				if ferr == nil && full.Changed {
					seq++
					pkt, perr := buildStreamPacket(seq, full, prod.host, targetName, actualWinID, 0)
					if perr == nil {
						prod.deliverToNeedFull(pkt)
					}
				}
			}
			idleTicks++
			if idleTicks >= cuIdleBackoffTicks {
				interval = prod.spec.idleInterval
			}
			timer.Reset(interval)
			continue
		}

		idleTicks = 0
		interval = prod.spec.activeInterval
		fps := 0.0
		if !lastEmit.IsZero() {
			if dt := now.Sub(lastEmit).Seconds(); dt > 0.05 {
				fps = 1.0 / dt
			}
		}
		lastEmit = now
		seq++

		deltaPkt, err := buildStreamPacket(seq, delta, prod.host, targetName, actualWinID, fps)
		if err != nil {
			timer.Reset(interval)
			continue
		}

		var fullPkt *cuEncodedPacket
		if delta.Full {
			fullPkt = deltaPkt
		} else if anyNeedFull {
			if full, ferr := cu.EncodeDeltaFrame(nil, currRGBA, prod.spec.quality, true); ferr == nil && full.Changed {
				fullPkt, _ = buildStreamPacket(seq, full, prod.host, targetName, actualWinID, fps)
			}
		}

		prod.broadcast(deltaPkt, fullPkt)
		prevRGBA = currRGBA
		timer.Reset(interval)
	}
}

func buildStreamPacket(seq int64, f cu.DeltaFrame, host, target string, winID uint32, fps float64) (*cuEncodedPacket, error) {
	kind := "patch"
	if f.Full {
		kind = "full"
	}
	wire, err := encodeCUPacket(api.CUStreamHeader{
		Seq:      seq,
		Kind:     kind,
		MIME:     f.MIME,
		W:        f.W,
		H:        f.H,
		Host:     host,
		OS:       runtime.GOOS,
		Target:   target,
		WindowID: winID,
		FPS:      fps,
	}, f.Patches...)
	if err != nil {
		return nil, err
	}
	return &cuEncodedPacket{seq: seq, full: f.Full, wire: wire}, nil
}

func (p *cuStreamProducer) anySubscriberNeedsFull() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	for sub := range p.subs {
		sub.mu.Lock()
		need := sub.needFull
		sub.mu.Unlock()
		if need {
			return true
		}
	}
	return false
}

func (p *cuStreamProducer) deliverToNeedFull(fullPkt *cuEncodedPacket) {
	p.mu.Lock()
	p.last = fullPkt
	for sub := range p.subs {
		sub.mu.Lock()
		need := sub.needFull
		sub.mu.Unlock()
		if need {
			sub.deliver(fullPkt)
		}
	}
	p.mu.Unlock()
}

func (p *cuStreamProducer) broadcast(deltaPkt, fullPkt *cuEncodedPacket) {
	p.mu.Lock()
	if fullPkt != nil {
		p.last = fullPkt
	}
	for sub := range p.subs {
		sub.mu.Lock()
		need := sub.needFull
		sub.mu.Unlock()
		if need && fullPkt != nil {
			sub.deliver(fullPkt)
		} else {
			sub.deliver(deltaPkt)
		}
	}
	p.mu.Unlock()
}

func (h *cuHost) broadcastError(prod *cuStreamProducer, seq *int64, msg string) {
	*seq++
	wire, err := encodeCUPacket(api.CUStreamHeader{
		Seq:   *seq,
		Kind:  "error",
		Host:  prod.host,
		OS:    runtime.GOOS,
		Error: msg,
	})
	if err != nil {
		return
	}
	pkt := &cuEncodedPacket{seq: *seq, full: true, wire: wire, deltaErr: true}
	prod.mu.Lock()
	for sub := range prod.subs {
		sub.deliver(pkt)
	}
	prod.mu.Unlock()
}

func captureLiveTarget(ctx context.Context, backend cu.Backend, windowID uint32) (image.Image, string, uint32, error) {
	if windowID != 0 {
		if wb, ok := backend.(cu.WindowBackend); ok {
			wins, err := wb.Windows()
			if err == nil {
				for _, w := range wins {
					if w.ID == windowID {
						if img, cerr := wb.CaptureWindow(ctx, w); cerr == nil && img != nil {
							return img, cuTargetLabel(&w, cu.Display{}), w.ID, nil
						}
						break
					}
				}
			}
		}
	}
	displays, err := backend.Displays()
	if err != nil {
		return nil, "", 0, err
	}
	if len(displays) == 0 {
		return nil, "", 0, fmt.Errorf("no display available")
	}
	disp := displays[0]
	for _, d := range displays {
		if d.Main {
			disp = d
			break
		}
	}
	img, err := backend.Capture(ctx, disp)
	if err != nil {
		return nil, "", 0, err
	}
	return img, cuTargetLabel(nil, disp), 0, nil
}

func cuTargetLabel(w *cu.Window, d cu.Display) string {
	if w != nil {
		app := strings.TrimSpace(w.App)
		title := strings.TrimSpace(w.Title)
		if app != "" && title != "" && !strings.EqualFold(app, title) {
			return truncateRunes(app+" "+title, 48)
		}
		if title != "" {
			return truncateRunes(title, 48)
		}
		if app != "" {
			return truncateRunes(app, 48)
		}
	}
	if d.Index > 0 {
		return fmt.Sprintf("Display %d", d.Index+1)
	}
	return "Desktop"
}

func truncateRunes(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max-1]) + "…"
}

func summarizeCUScript(script string) (op string, summary string) {
	var lines []string
	for _, raw := range strings.Split(script, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		lines = append(lines, line)
	}
	if len(lines) == 0 {
		return "cu", "cu"
	}
	// Prefer the most informative action line (skipping plain wait/status when paired with an action).
	picked := lines[len(lines)-1]
	for i := len(lines) - 1; i >= 0; i-- {
		fields := strings.Fields(lines[i])
		if len(fields) == 0 {
			continue
		}
		cmd := strings.ToLower(fields[0])
		if cmd != "wait" && cmd != "status" && cmd != "version" {
			picked = lines[i]
			break
		}
	}
	fields := strings.Fields(picked)
	if len(fields) > 0 {
		op = strings.ToLower(fields[0])
	}
	summary = truncateRunes(picked, 56)
	if len(lines) > 1 {
		summary = fmt.Sprintf("%s (+%d)", truncateRunes(picked, 48), len(lines)-1)
	}
	return op, summary
}

func (s *Server) cuChannelOf(sessionID string) string {
	if sessionID == "" {
		return ""
	}
	if s.route != nil {
		if call, ok := s.route.WorkChannel(sessionID); ok && call.Channel != "" {
			return call.Channel
		}
	}
	if s.ch != nil {
		if chs := s.ch.Of(sessionID); len(chs) > 0 {
			return chs[0]
		}
	}
	return ""
}

// recordCUActivity records the latest model ICU step and compact preview image
// on the channel, broadcasting lightweight metadata via hub key "cu:<channel>".
func (s *Server) recordCUActivity(c caller, req api.CURun, targetHost string, res api.CUResult, previewJPEG []byte, previewW, previewH int) {
	ch := s.cuChannelOf(c.session)
	if ch == "" {
		return
	}
	if len(previewJPEG) == 0 && res.MarkedBase64 != "" {
		previewJPEG, previewW, previewH = decodePreviewThumbnail(res.MarkedBase64, 480, 65)
	}
	op, summary := summarizeCUScript(req.Script)
	if res.ActionOp != "" {
		op = res.ActionOp
	}
	summary = s.MaskText(summary)
	errMsg := s.MaskText(res.Error)
	agentLabel := ""
	if c.session != "" {
		if s.ch != nil {
			agentLabel = s.ch.Shown(c.session)
		}
		if agentLabel == "" {
			agentLabel = s.agentName(c.session)
		}
	}
	host := cmp.Or(strings.TrimSpace(targetHost), place.At(place.Host, s.ownName()))
	now := time.Now().UnixMilli()

	s.cu.live.mu.Lock()
	s.cu.live.ensureInitLocked()
	rec := s.cu.live.channels[ch]
	if rec == nil {
		rec = &cuChannelRecord{state: api.CULiveState{Channel: ch}}
		s.cu.live.channels[ch] = rec
	}
	rec.state.Seq++
	rec.state.Active = true
	rec.state.Host = host
	if res.HostOS != "" {
		rec.state.OS = res.HostOS
	}
	rec.state.LiveCap = true
	if res.Target != "" {
		rec.state.Target = res.Target
	}
	if res.WindowID != 0 || res.Target != "" {
		rec.state.WindowID = res.WindowID
	}
	if res.DisplayID != 0 {
		rec.state.DisplayID = res.DisplayID
	}
	if res.OutW > 0 && res.OutH > 0 {
		rec.state.OutW, rec.state.OutH = res.OutW, res.OutH
	}
	rec.state.UpdatedAt = now
	act := api.CUAction{
		Seq:     rec.state.Seq,
		At:      now,
		Agent:   agentLabel,
		Session: c.session,
		Op:      op,
		Summary: summary,
		OK:      res.OK,
		Error:   errMsg,
		Host:    host,
		Target:  cmp.Or(res.Target, rec.state.Target),
		X:       res.ActionX,
		Y:       res.ActionY,
		HasPt:   res.ActionHasPt,
	}
	rec.state.Actions = append(rec.state.Actions, act)
	if len(rec.state.Actions) > cuMaxActionsPerChannel {
		rec.state.Actions = rec.state.Actions[len(rec.state.Actions)-cuMaxActionsPerChannel:]
	}
	if len(previewJPEG) > 0 {
		rec.cachedJPEG = previewJPEG
		rec.cachedW = previewW
		rec.cachedH = previewH
	}
	pub := rec.state
	pub.Actions = slices.Clone(pub.Actions)
	s.cu.live.mu.Unlock()

	if s.hub != nil {
		s.hub.Set("cu:"+ch, pub)
	}
	s.cu.live.notifyAllProducers()
}

func decodePreviewThumbnail(b64 string, maxW, quality int) ([]byte, int, int) {
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(b64))
	if err != nil || len(raw) == 0 {
		return nil, 0, 0
	}
	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, 0, 0
	}
	scaled := cu.EncodePreviewRGBA(img, maxW)
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, scaled, &jpeg.Options{Quality: quality}); err != nil {
		return nil, 0, 0
	}
	b := scaled.Bounds()
	return buf.Bytes(), b.Dx(), b.Dy()
}

func (s *Server) cuHosts(w http.ResponseWriter, r *http.Request) {
	c := callerOf(r)
	var out []api.CUHostInfo
	if s.usesWhole(c, store.Host) {
		out = append(out, api.CUHostInfo{
			Host:      place.At(place.Host, s.ownName()),
			Name:      s.ownName(),
			OS:        runtime.GOOS,
			Supported: s.cu.usable(),
			Local:     true,
		})
	}
	var links []api.CUHostInfo
	for _, e := range s.gate().Access().Endpoints {
		if !isNode(e) || !s.nodeOnline(e.ID) {
			continue
		}
		if err := s.receivedNodeAdmin(c, e.ID); err != nil {
			continue
		}
		links = append(links, api.CUHostInfo{
			Host:      place.At(place.Host, e.Name),
			Name:      e.Name,
			Supported: true,
		})
	}
	slices.SortFunc(links, func(a, b api.CUHostInfo) int { return strings.Compare(a.Name, b.Name) })
	out = append(out, links...)
	reply(w, http.StatusOK, out)
}

func (s *Server) cuStream(w http.ResponseWriter, r *http.Request) {
	c := callerOf(r)
	q := r.URL.Query()
	channelID := strings.TrimSpace(q.Get("channel"))
	ref := strings.TrimSpace(q.Get("computer"))
	tier := cuTier(q.Get("tier"))
	var windowID uint32
	if rawWin := strings.TrimSpace(q.Get("window")); rawWin != "" {
		if n, err := strconv.ParseUint(rawWin, 10, 32); err == nil {
			windowID = uint32(n)
		}
	}

	var (
		cachedState api.CULiveState
		cachedJPEG  []byte
		cachedW     int
		cachedH     int
		hasCached   bool
	)
	if channelID != "" {
		if !s.nonGuest(c) && !s.seesID(c, channelID) {
			s.forbid(w, r, nil)
			return
		}
		cachedState, cachedJPEG, cachedW, cachedH, hasCached = s.cu.live.channelSnapshot(channelID)
		if ref == "" && hasCached && cachedState.Host != "" {
			ref = cachedState.Host
		}
		if windowID == 0 && hasCached && cachedState.WindowID != 0 {
			windowID = cachedState.WindowID
		}
	}

	comp, _, whole := place.Ref(ref)
	if whole && comp != "" && !strings.EqualFold(comp, place.Host) {
		s.cuUnsupportedComputer(w, c)
		return
	}
	at, err := s.placeID(c, ref)
	if placeError(w, err) {
		return
	}
	if err != nil {
		s.error(w, r, err)
		return
	}

	switch at.Kind {
	case placeNode:
		if err := s.mayReachNode(c, at.ID); err != nil {
			s.forbid(w, r, err)
			return
		}
		fwd := r.Clone(r.Context())
		fq := fwd.URL.Query()
		fq.Del("computer")
		fq.Del("channel")
		fq.Set("tier", tier.name)
		if windowID != 0 {
			fq.Set("window", strconv.FormatUint(uint64(windowID), 10))
		} else {
			fq.Del("window")
		}
		fwd.URL.RawQuery = fq.Encode()

		resp := s.nodeResponse(w, fwd, at.ID, "/v1/internal/cu/stream", nil)
		if resp == nil {
			return
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			if resp.StatusCode == http.StatusNotImplemented && hasCached && len(cachedJPEG) > 0 {
				s.serveCachedOnlyStream(w, cachedState, cachedJPEG, cachedW, cachedH, "live preview unavailable on target host")
				return
			}
			w.Header().Set("Content-Type", cmp.Or(resp.Header.Get("Content-Type"), "application/json"))
			w.Header().Set("Cache-Control", "no-store")
			w.WriteHeader(resp.StatusCode)
			_, _ = io.Copy(w, resp.Body)
			return
		}
		s.beginCUStreamHeaders(w)
		if hasCached && len(cachedJPEG) > 0 {
			s.writeCachedSeedFrame(w, cachedState, cachedJPEG, cachedW, cachedH)
		}
		copyFlush(w, resp.Body)

	case placeHere:
		if err := s.termsAt(c, ""); err != nil {
			s.forbid(w, r, err)
			return
		}
		if !s.cu.usable() {
			if hasCached && len(cachedJPEG) > 0 {
				s.serveCachedOnlyStream(w, cachedState, cachedJPEG, cachedW, cachedH, "live preview unavailable on "+runtime.GOOS)
				return
			}
			msg := "native cu live stream requires macOS, Windows, or Linux with an X11/VNC or Wayland session (this host runs " + runtime.GOOS + "). " + s.cuHostsHint(c)
			refuse(w, http.StatusNotImplemented, "cu_not_supported", msg)
			return
		}
		s.beginCUStreamHeaders(w)
		if hasCached && len(cachedJPEG) > 0 {
			s.writeCachedSeedFrame(w, cachedState, cachedJPEG, cachedW, cachedH)
		}
		s.serveLocalCUStream(w, r, place.At(place.Host, s.ownName()), windowID, tier)

	default:
		s.cuUnsupportedComputer(w, c)
	}
}

func (s *Server) beginCUStreamHeaders(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	if fl, ok := w.(http.Flusher); ok {
		fl.Flush()
	}
}

func (s *Server) writeCachedSeedFrame(w http.ResponseWriter, st api.CULiveState, jpegBytes []byte, width, height int) {
	wire, err := encodeCUPacket(api.CUStreamHeader{
		Seq:      0,
		Kind:     "full",
		MIME:     "image/jpeg",
		W:        width,
		H:        height,
		Host:     st.Host,
		OS:       st.OS,
		Target:   st.Target,
		WindowID: st.WindowID,
	}, cu.DeltaPatch{X: 0, Y: 0, W: width, H: height, Data: jpegBytes})
	if err != nil {
		return
	}
	_, _ = w.Write(wire)
	if fl, ok := w.(http.Flusher); ok {
		fl.Flush()
	}
}

func (s *Server) serveCachedOnlyStream(w http.ResponseWriter, st api.CULiveState, jpegBytes []byte, width, height int, reason string) {
	s.beginCUStreamHeaders(w)
	s.writeCachedSeedFrame(w, st, jpegBytes, width, height)
	if wire, err := encodeCUPacket(api.CUStreamHeader{
		Seq:   1,
		Kind:  "error",
		Host:  st.Host,
		OS:    st.OS,
		Error: reason,
	}); err == nil {
		_, _ = w.Write(wire)
		if fl, ok := w.(http.Flusher); ok {
			fl.Flush()
		}
	}
}

func (s *Server) serveLocalCUStream(w http.ResponseWriter, r *http.Request, hostName string, windowID uint32, spec cuTierSpec) {
	sub, unsub := s.cu.subscribe(hostName, windowID, spec)
	defer unsub()

	fl, _ := w.(http.Flusher)
	keepalive := time.NewTicker(cuStreamKeepalive)
	defer keepalive.Stop()

	keepaliveWire, _ := encodeCUPacket(api.CUStreamHeader{Kind: "keepalive"})

	for {
		select {
		case <-r.Context().Done():
			return
		case <-sub.notify:
			for {
				pkt := sub.take()
				if pkt == nil {
					break
				}
				if _, err := w.Write(pkt.wire); err != nil {
					return
				}
				if fl != nil {
					fl.Flush()
				}
			}
		case <-keepalive.C:
			if len(keepaliveWire) > 0 {
				if _, err := w.Write(keepaliveWire); err != nil {
					return
				}
				if fl != nil {
					fl.Flush()
				}
			}
		}
	}
}

// copyFlush streams upstream binary chunks through Link proxies with zero buffering delay.
func copyFlush(w http.ResponseWriter, src io.Reader) {
	fl, _ := w.(http.Flusher)
	buf := make([]byte, 32*1024)
	for {
		n, err := src.Read(buf)
		if n > 0 {
			if _, werr := w.Write(buf[:n]); werr != nil {
				return
			}
			if fl != nil {
				fl.Flush()
			}
		}
		if err != nil {
			return
		}
	}
}
