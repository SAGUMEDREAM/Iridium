package axnotice

import "testing"

// A command opened through another Iridium can report its error in several
// terminal reads. Do not send users to Accessibility for Automation or UI errors.
func TestCommandDenial(t *testing.T) {
	for _, s := range []string{
		"System Events got an error: osascript is not allowed assistive access. (-1719)",
		"System Events got an error: osascript is not allowed to send keystrokes. (1002)",
		"“系统事件”遇到一个错误：不允许“osascript”辅助访问。(-1719)",
	} {
		for i := 0; i <= len(s); i++ {
			var out Output
			if !out.match([]byte(s[:i])) && !out.match([]byte(s[i:])) {
				t.Fatalf("missed denial at split %d: %s", i, s)
			}
		}
	}
	for _, s := range []string{"Not authorized to send Apple events to System Events. (-1743)", "Can't get window 1. (-1719)", "permission denied"} {
		if denied([]byte(s)) {
			t.Errorf("unrelated error: %s", s)
		}
	}
}

func TestToolResultNotConversation(t *testing.T) {
	for _, tc := range []struct {
		line string
		want bool
	}{
		{`{"method":"item/completed","params":{"item":{"aggregatedOutput":"osascript is not allowed assistive access."}}}`, true},
		{`{"type":"user","message":{"content":[{"type":"tool_result","content":"osascript is not allowed assistive access."}]}}`, true},
		{`{"type":"user","message":{"content":[{"type":"text","text":"osascript is not allowed assistive access."}]}}`, false},
		{`{"method":"item/completed","params":{"item":{"command":"grep 'not allowed assistive access' log","aggregatedOutput":""}}}`, false},
	} {
		if toolDenied([]byte(tc.line)) != tc.want {
			t.Errorf("unexpected result for %s", tc.line)
		}
	}
}
