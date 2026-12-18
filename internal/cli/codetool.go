package cli

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"

	"github.com/kumoSleeping/iridium/internal/agents"
	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/passthrough"
)

// All calls within one program share the session's transport and deadline.
// On a computer only the session token identifies the caller. Keep the
// socket's login and credentials off the wire.
func newToolEnv(ctx context.Context) *env {
	e := newEnv(io.Discard, io.Discard)
	base, token := agents.ForwardEnv(os.Getenv)
	if base != "" {
		e.at = &At{Session: caller()}
		e.server = base
		e.hc.Transport = http.DefaultTransport
	} else {
		// A long-running MCP server creates one short-lived client per call.
		e.hc.Transport.(*http.Transport).DisableKeepAlives = true
	}
	e.hc.Transport = toolTransport{ctx, base, token, e.hc.Transport}
	e.hc.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return e
}

type toolTransport struct {
	ctx         context.Context
	base, token string
	next        http.RoundTripper
}

func (t toolTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	q := r.Clone(t.ctx)
	if t.base != "" {
		u, err := url.Parse(strings.TrimRight(t.base, "/") + r.URL.RequestURI())
		if err != nil {
			return nil, err
		}
		q.URL, q.Host = u, ""
		q.Header.Set("Authorization", "Bearer "+t.token)
	}
	return t.next.RoundTrip(q)
}

func (e *env) exchangeFile(in passthrough.FileRequest) (out passthrough.FileReply, err error) {
	err = e.do(http.MethodPost, "/v1/internal/files/tool", in, &out)
	return
}

func (e *env) exchangeCURun(in api.CURun) (out api.CUResult, err error) {
	err = e.do(http.MethodPost, "/v1/internal/cu/run", in, &out)
	return
}

func (e *env) exchangeInjectImages(in api.InjectImages) (out api.InjectImagesResult, err error) {
	err = e.do(http.MethodPost, "/v1/internal/sessions/inject-image", in, &out)
	return
}

func (e *env) loadImage(p string) ([]byte, error) {
	if passthrough.IsVirtual(p) {
		rep, err := e.exchangeFile(passthrough.FileRequest{Path: p})
		if err != nil {
			return nil, err
		}
		if rep.Missing {
			return nil, os.ErrNotExist
		}
		return rep.Data, nil
	}
	return readLocalImage(p)
}
