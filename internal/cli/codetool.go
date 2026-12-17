package cli

import (
	"context"
	"encoding/json"
	"errors"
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

func (e *env) exchangeTermRun(in api.TermRun) (out api.TermScreen, err error) {
	err = e.do(http.MethodPost, "/v1/internal/terms/run", in, &out)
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

func (e *env) codeAPI(method, path string, body json.RawMessage) (any, error) {
	path = strings.TrimPrefix(strings.TrimPrefix(path, "/"), "v1/")
	route, _, _ := strings.Cut(path, "?")
	if path == "" || strings.HasPrefix(path, "/") || strings.Contains(route, "://") {
		return nil, errors.New("expected an ir api path or Satori method")
	}
	c := &apiCall{method: strings.ToUpper(method), path: "/v1/" + path, raw: body,
		satori: !strings.Contains(route, "/"), body: map[string]any{}}
	resp, err := e.send(c)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, (6<<20)+1))
	if err != nil {
		return nil, err
	}
	if len(data) > 6<<20 {
		return nil, errors.New("ir.api response exceeds 6 MiB")
	}
	if len(data) == 0 {
		return nil, nil
	}
	var out any
	if err = json.Unmarshal(data, &out); err != nil {
		return nil, errors.New("ir.api expected a JSON response")
	}
	return out, nil
}
