package server

import (
	"net/http"
	"net/http/pprof"

	"github.com/kumoSleeping/iridium/internal/access"
)

func init() {
	// Importing net/http/pprof registers handlers on http.DefaultServeMux.
	// Reset DefaultServeMux so pprof is never exposed outside our explicit local unix-socket mux.
	http.DefaultServeMux = http.NewServeMux()
}

// pprofRoutes mounts Go runtime profiling strictly on the local 0600 Unix socket mux.
func (s *Server) pprofRoutes(mux *http.ServeMux) {
	onlySocket := func(h http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			c := callerOf(r)
			if !c.socket || c.Limited || (!c.Host() && !s.canAdmin(c)) {
				s.forbid(w, r, &access.Denied{What: "reading runtime profiles", Rule: "only the local 0600 unix socket may access /debug/pprof/"})
				return
			}
			h(w, r)
		}
	}
	mux.HandleFunc("GET /debug/pprof/", onlySocket(pprof.Index))
	mux.HandleFunc("GET /debug/pprof/cmdline", onlySocket(pprof.Cmdline))
	mux.HandleFunc("GET /debug/pprof/profile", onlySocket(pprof.Profile))
	mux.HandleFunc("GET /debug/pprof/symbol", onlySocket(pprof.Symbol))
	mux.HandleFunc("POST /debug/pprof/symbol", onlySocket(pprof.Symbol))
	mux.HandleFunc("GET /debug/pprof/trace", onlySocket(pprof.Trace))
}
