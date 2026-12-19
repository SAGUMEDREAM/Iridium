package server

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"slices"
	"strings"
	"testing"
)

// TestMayScan guards docs/may.md:
//   - Direct permission/holder calls outside may.go may only decrease; update
//     these exact counts whenever a site migrates to may/holders.
//   - Functions calling websocket.Accept or Hijack must call s.admit unless
//     explicitly listed below with a reason.
//   - receivedGrant may only appear in the listed display/hint files.
func TestMayScan(t *testing.T) {
	t.Parallel()
	wantCalls := map[string]int{
		"s.can":           27,
		"linkRights":      12,
		"linkGrant":       4,
		"liveTurnHolders": 6,
		".linkHolders":    1,
		"checkMachineOne": 0,
		"turnMay":         0,
		"turnCandidates":  0,
		"selectHolder":    0,
		"linkTurnHolders": 0,
	}
	wantSocketExceptions := map[string]string{
		"linkpeer.go:linkPeerAccept":   "Link node-to-node peer transport (not a user/machine lease)",
		"linksessions.go:linkSessions": "Link node-to-node sessions transport (not a user/machine lease)",
		"terms.go:nodeTermSocket":      "proxy pipe to peer termSocket, which enforces s.admit on the target machine",
	}
	wantReceivedGrantFiles := []string{
		"guestcan.go",
		"linkaccess.go",
		"linkremote.go",
		"nodes.go",
		"origin.go",
		"watchdog.go",
	}

	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	gotCalls := map[string]int{}
	var gotSockets []string
	gotReceived := map[string]bool{}

	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") || name == "may.go" {
			continue
		}
		f, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range f.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			hasSocket := false
			hasAdmit := false
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				switch x := n.(type) {
				case *ast.SelectorExpr:
					if x.Sel.Name == "linkHolders" {
						gotCalls[".linkHolders"]++
					}
				case *ast.CallExpr:
					switch callee := x.Fun.(type) {
					case *ast.Ident:
						if _, tracked := wantCalls[callee.Name]; tracked {
							gotCalls[callee.Name]++
						}
					case *ast.SelectorExpr:
						if id, ok := callee.X.(*ast.Ident); ok && id.Name == "s" {
							switch callee.Sel.Name {
							case "can":
								gotCalls["s.can"]++
							case "linkRights":
								gotCalls["linkRights"]++
							case "linkGrant":
								gotCalls["linkGrant"]++
							case "liveTurnHolders":
								gotCalls["liveTurnHolders"]++
							case "checkMachineOne":
								gotCalls["checkMachineOne"]++
							case "turnMay":
								gotCalls["turnMay"]++
							case "turnCandidates":
								gotCalls["turnCandidates"]++
							case "linkTurnHolders":
								gotCalls["linkTurnHolders"]++
							case "admit":
								hasAdmit = true
							case "receivedGrant":
								gotReceived[name] = true
							}
						}
						if id, ok := callee.X.(*ast.Ident); ok && id.Name == "websocket" && callee.Sel.Name == "Accept" {
							hasSocket = true
						}
						if callee.Sel.Name == "Hijack" {
							hasSocket = true
						}
					}
				}
				return true
			})
			if hasSocket && !hasAdmit {
				gotSockets = append(gotSockets, name+":"+fn.Name.Name)
			}
		}
	}

	for name, want := range wantCalls {
		if got := gotCalls[name]; got != want {
			t.Errorf("%s outside may.go: got %d, want %d (only decrease; update may_scan_test.go after migrating)", name, got, want)
		}
	}
	slices.Sort(gotSockets)
	var wantSockets []string
	for k := range wantSocketExceptions {
		wantSockets = append(wantSockets, k)
	}
	slices.Sort(wantSockets)
	if !slices.Equal(gotSockets, wantSockets) {
		t.Errorf("websocket/Hijack functions without s.admit:\ngot:  %v\nwant: %v", gotSockets, wantSockets)
	}
	var gotRecv []string
	for f := range gotReceived {
		gotRecv = append(gotRecv, f)
	}
	slices.Sort(gotRecv)
	if !slices.Equal(gotRecv, wantReceivedGrantFiles) {
		t.Errorf("receivedGrant files:\ngot:  %v\nwant: %v", gotRecv, wantReceivedGrantFiles)
	}
}
