package satori

import (
	"encoding/json"
	"net/http"
	"net/url"
	"regexp"
	"strings"
)

// Files of another Iridium's channel (docs/link.md "附件"): that Iridium writes each as Satori
// does, src an internal: URL of its own, for the login it was asked as (the Link's); here they
// carry node, the Iridium they are of (server's nodeIDs.fileTag). A reader here is given them
// by an internal: URL of its own, the session and the ref said with that node
// ("<node>/<id>", escaped), and reads them through GET /v1/proxy/{url} as it reads this
// Iridium's (serveProxy: NodeFiler). Before, the URL was that Iridium's for the Link: no one here
// could read it (an agent was told no_such_login).

// NodeFiler is a Backend that serves a file of another Iridium's channel (id "<node>/<channel>",
// ref "<node>/<ref>") to c, as that Iridium allows c; false: not one it knows.
type NodeFiler interface {
	ServeNodeFile(w http.ResponseWriter, r *http.Request, c Caller, id, ref string) bool
}

// nodeFileTags are file elements with an internal: src and a node.
var nodeFileTags = regexp.MustCompile(`<(?:img|image|video|audio|file)\s[^<>]*\bsrc="internal:[^"]*"[^<>]*/>`)

// nodeFiles is content with each file of another Iridium's (one with node) given an internal:
// URL of login of app's, read here.
func nodeFiles(content, app, login string) string {
	if app == "" || login == "" || !strings.Contains(content, `src="internal:`) || !strings.Contains(content, "node=") {
		return content
	}
	return nodeFileTags.ReplaceAllStringFunc(content, func(tag string) string {
		els := Parse(tag)
		if len(els) != 1 || len(els[0].Children) > 0 {
			return tag
		}
		e := els[0]
		node := e.Attr("node")
		_, _, path, ok := parseInternal(e.Attr("src"))
		if node == "" || !ok {
			return tag
		}
		id, ref, ok := fileOf(path)
		if !ok {
			return tag
		}
		if !strings.HasPrefix(id, node+"/") {
			id = node + "/" + id
		}
		if !strings.HasPrefix(ref, node+"/") {
			ref = node + "/" + ref
		}
		for i := range e.Attrs {
			if e.Attrs[i].Key == "src" {
				e.Attrs[i].Value = internalURL(app, login, url.PathEscape(id), url.PathEscape(ref))
			}
		}
		return String([]Element{e})
	})
}

// nodeFilesIn is raw, an answer of another Iridium's (forward), with the files in each content
// in it given login of app's URLs (nodeFiles).
func nodeFilesIn(raw json.RawMessage, app, login string) json.RawMessage {
	if !strings.Contains(string(raw), "internal:") {
		return raw
	}
	var v any
	if json.Unmarshal(raw, &v) != nil {
		return raw
	}
	var walk func(any)
	walk = func(v any) {
		switch x := v.(type) {
		case []any:
			for _, e := range x {
				walk(e)
			}
		case map[string]any:
			for k, e := range x {
				if t, ok := e.(string); ok && k == "content" {
					x[k] = nodeFiles(t, app, login)
					continue
				}
				walk(e)
			}
		}
	}
	walk(v)
	out, err := json.Marshal(v)
	if err != nil {
		return raw
	}
	return out
}
