package satori

import (
	"regexp"
	"strings"
)

// MaxReplyButtons is the maximum number of quick-action <button> tags extracted from one reply.
const MaxReplyButtons = 4

// WaitTarget is one <at ... wait="..."/> target extracted from an agent's reply.
type WaitTarget struct {
	Name        string `json:"name,omitempty"`
	Platform    string `json:"platform,omitempty"`
	HasPlatform bool   `json:"-"`
	ID          string `json:"id,omitempty"`
	Wait        string `json:"wait,omitempty"`
}

// ReplyButton is an interactive quick-action button attached below an agent's reply:
// <button type="send" [text="..."]>Label</button> or
// <button type="secret" name="..." [note="..."]>Label</button>.
type ReplyButton struct {
	Type  string `json:"type"`
	Label string `json:"label"`
	Text  string `json:"text,omitempty"`
	Name  string `json:"name,omitempty"`
	Note  string `json:"note,omitempty"`
}

// TurnStatus is the channel status and optional quick buttons declared inline by an agent:
// <iridium:done/>, <iridium:working/> (Working: its own background work goes on and it reports
// by itself; nobody is waited on, kumo, 2026-12-15), <at [name="..."] [platform="..."] [id="..."]
// wait="one short line"/>, and up to MaxReplyButtons <button type="send|secret" ...>Label</button> tags.
type TurnStatus struct {
	Has     bool
	Working bool
	Need    string
	Waits   []WaitTarget
	Buttons []ReplyButton
}

var (
	reDoneTag   = regexp.MustCompile(`^<iridium:(done|working)(?:\s*/>|\s*>\s*</iridium:(?:done|working)>)`)
	reAtTag     = regexp.MustCompile(`^<at(?:\s+[^>]*?)?\s*(?:/>|>\s*</at>)`)
	reButtonTag = regexp.MustCompile(`^<button(?:\s+[^>]*?)?\s*(?:/>|>([\s\S]*?)</button>)`)
)

// ExtractStatus scans text outside Markdown fenced code blocks and inline code spans for
// <iridium:done/>, <iridium:working/>, <at ... wait="..."/>, and <button type="send|secret" ...>Label</button>.
//
//   - <iridium:done/> is stripped and sets Has=true; <iridium:working/> too, and Working.
//   - <at ... wait="..."/> sets Has=true and records a WaitTarget; wait takes precedence over
//     <iridium:done/> (last non-empty wait wins for Need). When the <at ... wait="..."/> stands
//     alone on its own line (or omits both name and id), it is stripped from the displayed body;
//     when it appears inline inside prose, a clean <at .../> without the wait attribute stays in
//     the sentence so prose reads naturally while the wait footer renders below the message.
//   - Plain <at .../> without a non-empty wait attribute is left untouched.
//   - <button type="send|secret" ...>Label</button> tags (up to MaxReplyButtons) are extracted
//     and stripped from the displayed body.
func ExtractStatus(text string) (string, TurnStatus) {
	if !strings.Contains(text, "<iridium:") && !strings.Contains(text, "<at") && !strings.Contains(text, "<button") {
		return text, TurnStatus{}
	}
	var out strings.Builder
	var st TurnStatus
	changed := false
	n := len(text)
	i := 0
	atLineStart := true
	var fenceChar byte
	fenceLen := 0
	inCode := 0

	for i < n {
		// Track fenced code blocks at line starts (``` or ~~~).
		if atLineStart && inCode == 0 {
			j := i
			for j < n && j-i < 3 && text[j] == ' ' {
				j++
			}
			if j < n && (text[j] == '`' || text[j] == '~') {
				ch := text[j]
				k := j
				for k < n && text[k] == ch {
					k++
				}
				runLen := k - j
				if fenceLen == 0 && runLen >= 3 {
					fenceChar, fenceLen = ch, runLen
					lineEnd := strings.IndexByte(text[i:], '\n')
					if lineEnd < 0 {
						out.WriteString(text[i:])
						break
					}
					out.WriteString(text[i : i+lineEnd+1])
					i += lineEnd + 1
					atLineStart = true
					continue
				}
				if fenceLen > 0 && ch == fenceChar && runLen >= fenceLen {
					rest := text[k:]
					lineEnd := strings.IndexByte(rest, '\n')
					tail := rest
					if lineEnd >= 0 {
						tail = rest[:lineEnd]
					}
					if strings.TrimSpace(tail) == "" {
						fenceChar, fenceLen = 0, 0
						if lineEnd < 0 {
							out.WriteString(text[i:])
							break
						}
						out.WriteString(text[i : k+lineEnd+1])
						i = k + lineEnd + 1
						atLineStart = true
						continue
					}
				}
			}
		}

		// Inside a fenced code block: copy full line untouched.
		if fenceLen > 0 {
			lineEnd := strings.IndexByte(text[i:], '\n')
			if lineEnd < 0 {
				out.WriteString(text[i:])
				break
			}
			out.WriteString(text[i : i+lineEnd+1])
			i += lineEnd + 1
			atLineStart = true
			continue
		}

		// Track inline code spans (`...`).
		if text[i] == '`' {
			k := i
			for k < n && text[k] == '`' {
				k++
			}
			runLen := k - i
			if inCode == 0 {
				inCode = runLen
			} else if inCode == runLen {
				inCode = 0
			}
			out.WriteString(text[i:k])
			i = k
			atLineStart = false
			continue
		}

		// Outside code: match <iridium:done/>, <iridium:working/>, <at ... wait="..."/>, or <button ...>.
		if inCode == 0 && text[i] == '<' {
			if strings.HasPrefix(text[i:], "<iridium:") {
				if m := reDoneTag.FindStringSubmatchIndex(text[i:]); m != nil {
					st.Has = true
					st.Working = st.Working || text[i+m[2]:i+m[3]] == "working"
					changed = true
					i += m[1]
					i = skipTrailingTagSpace(&out, text, i, atLineStart)
					atLineStart = i == 0 || text[i-1] == '\n'
					continue
				}
			}
			if strings.HasPrefix(text[i:], "<at") && (i+3 == n || text[i+3] == ' ' || text[i+3] == '\t' || text[i+3] == '\n' || text[i+3] == '/' || text[i+3] == '>') {
				if m := reAtTag.FindStringIndex(text[i:]); m != nil {
					raw := text[i : i+m[1]]
					if el, ok := parseSingleTag(raw, "at"); ok {
						wait := oneLineText(el.Attr("wait"))
						if wait != "" {
							st.Has = true
							changed = true
							st.Need = wait
							wt := WaitTarget{
								Name:        strings.TrimSpace(el.Attr("name")),
								Platform:    strings.TrimSpace(el.Attr("platform")),
								HasPlatform: el.Has("platform"),
								ID:          strings.TrimSpace(el.Attr("id")),
								Wait:        wait,
							}
							st.Waits = append(st.Waits, wt)
							after := i + m[1]
							lineStart := onlySpacesSinceNewline(out.String())
							standalone := (wt.Name == "" && wt.ID == "") ||
								(lineStart && restOfLineOnlyStatusTags(text, after)) ||
								(endsWithSentenceBoundary(out.String()) && restOfTextOnlyStatusTags(text, after))
							if standalone {
								i = skipTrailingTagSpace(&out, text, after, lineStart)
								atLineStart = i == 0 || text[i-1] == '\n'
							} else {
								out.WriteString(cleanAtTag(el))
								i = after
								atLineStart = false
							}
							continue
						}
					}
				}
			}
			if strings.HasPrefix(text[i:], "<button") && (i+7 == n || text[i+7] == ' ' || text[i+7] == '\t' || text[i+7] == '\n' || text[i+7] == '/' || text[i+7] == '>') {
				if m := reButtonTag.FindStringSubmatchIndex(text[i:]); m != nil {
					raw := text[i : i+m[1]]
					if btn, ok := parseReplyButton(raw); ok {
						changed = true
						if len(st.Buttons) < MaxReplyButtons {
							st.Buttons = append(st.Buttons, btn)
						}
						i += m[1]
						i = skipTrailingTagSpace(&out, text, i, atLineStart)
						atLineStart = i == 0 || text[i-1] == '\n'
						continue
					}
				}
			}
		}

		b := text[i]
		out.WriteByte(b)
		atLineStart = b == '\n'
		i++
	}

	if !changed {
		return text, TurnStatus{}
	}
	return strings.TrimRight(out.String(), " \t\r\n"), st
}

func oneLineText(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

func parseSingleTag(raw, typ string) (Element, bool) {
	els := Parse(raw)
	if len(els) != 1 || els[0].Type != typ {
		return Element{}, false
	}
	return els[0], true
}

func cleanAtTag(el Element) string {
	var attrs []Attr
	for _, a := range el.Attrs {
		if a.Key == "wait" {
			continue
		}
		attrs = append(attrs, a)
	}
	return String([]Element{{Type: "at", Attrs: attrs}})
}

func parseReplyButton(raw string) (ReplyButton, bool) {
	el, ok := parseSingleTag(raw, "button")
	if !ok {
		return ReplyButton{}, false
	}
	typ := strings.ToLower(strings.TrimSpace(el.Attr("type")))
	label := oneLineText(Plain(el.Children, nil))
	switch typ {
	case "send":
		text := oneLineText(el.Attr("text"))
		if label == "" {
			label = text
		}
		if label == "" {
			return ReplyButton{}, false
		}
		if text == "" {
			text = label
		}
		return ReplyButton{Type: "send", Label: label, Text: text}, true
	case "secret":
		name := strings.TrimSpace(el.Attr("name"))
		if name == "" {
			return ReplyButton{}, false
		}
		if label == "" {
			label = name
		}
		note := oneLineText(el.Attr("note"))
		return ReplyButton{Type: "secret", Label: label, Name: name, Note: note}, true
	default:
		return ReplyButton{}, false
	}
}

func onlySpacesSinceNewline(s string) bool {
	for i := len(s) - 1; i >= 0; i-- {
		switch s[i] {
		case '\n':
			return true
		case ' ', '\t':
			continue
		default:
			return false
		}
	}
	return true
}

func endsWithSentenceBoundary(s string) bool {
	s = strings.TrimRight(s, " \t")
	if s == "" {
		return true
	}
	for _, suf := range []string{"\n", ".", "!", "?", ":", "。", "！", "？", "：", "）", ")", "]", "」", "”", "\""} {
		if strings.HasSuffix(s, suf) {
			return true
		}
	}
	return false
}

func restOfTextOnlyStatusTags(text string, i int) bool {
	n := len(text)
	for i < n {
		for i < n && (text[i] == ' ' || text[i] == '\t' || text[i] == '\n' || text[i] == '\r') {
			i++
		}
		if i == n {
			return true
		}
		if text[i] != '<' {
			return false
		}
		if strings.HasPrefix(text[i:], "<iridium:") {
			if m := reDoneTag.FindStringIndex(text[i:]); m != nil {
				i += m[1]
				continue
			}
		}
		if strings.HasPrefix(text[i:], "<at") {
			if m := reAtTag.FindStringIndex(text[i:]); m != nil {
				if el, ok := parseSingleTag(text[i:i+m[1]], "at"); ok && oneLineText(el.Attr("wait")) != "" {
					i += m[1]
					continue
				}
			}
		}
		if strings.HasPrefix(text[i:], "<button") {
			if m := reButtonTag.FindStringSubmatchIndex(text[i:]); m != nil {
				if _, ok := parseReplyButton(text[i : i+m[1]]); ok {
					i += m[1]
					continue
				}
			}
		}
		return false
	}
	return true
}

func restOfLineOnlyStatusTags(text string, i int) bool {
	n := len(text)
	for i < n {
		for i < n && (text[i] == ' ' || text[i] == '\t') {
			i++
		}
		if i == n || text[i] == '\n' || text[i] == '\r' {
			return true
		}
		if text[i] != '<' {
			return false
		}
		if strings.HasPrefix(text[i:], "<iridium:") {
			if m := reDoneTag.FindStringIndex(text[i:]); m != nil {
				i += m[1]
				continue
			}
		}
		if strings.HasPrefix(text[i:], "<at") {
			if m := reAtTag.FindStringIndex(text[i:]); m != nil {
				if el, ok := parseSingleTag(text[i:i+m[1]], "at"); ok && oneLineText(el.Attr("wait")) != "" {
					i += m[1]
					continue
				}
			}
		}
		if strings.HasPrefix(text[i:], "<button") {
			if m := reButtonTag.FindStringSubmatchIndex(text[i:]); m != nil {
				if _, ok := parseReplyButton(text[i : i+m[1]]); ok {
					i += m[1]
					continue
				}
			}
		}
		return false
	}
	return true
}

// skipTrailingTagSpace removes horizontal spaces and at most one newline left behind when a
// status or button tag occupied its own line or sat at the end of a line.
func skipTrailingTagSpace(out *strings.Builder, text string, i int, startedLine bool) int {
	j := i
	for j < len(text) && (text[j] == ' ' || text[j] == '\t') {
		j++
	}
	if startedLine {
		if j < len(text) && text[j] == '\n' {
			s := strings.TrimRight(out.String(), " \t")
			out.Reset()
			out.WriteString(s)
			return j + 1
		}
		if j+1 < len(text) && text[j] == '\r' && text[j+1] == '\n' {
			s := strings.TrimRight(out.String(), " \t")
			out.Reset()
			out.WriteString(s)
			return j + 2
		}
		if j == len(text) {
			s := strings.TrimRight(out.String(), " \t")
			out.Reset()
			out.WriteString(s)
			return j
		}
		return j
	}
	if j == len(text) || text[j] == '\n' || text[j] == '\r' {
		s := strings.TrimRight(out.String(), " \t")
		out.Reset()
		out.WriteString(s)
	}
	return i
}

// StripPendingStatusTail strips completed status/button tags and any incomplete trailing
// <iridium:done, <iridium:working, <button, or <at ... wait= fragment during live streaming so users do not see
// raw status XML flicker while an agent is finishing its reply.
func StripPendingStatusTail(text string) string {
	clean, _ := ExtractStatus(text)
	idx := strings.LastIndexByte(clean, '<')
	if idx < 0 {
		return clean
	}
	if inOpenCode(clean[:idx]) {
		return clean
	}
	tail := clean[idx:]
	if isPendingStatusPrefix(tail) {
		return strings.TrimRight(clean[:idx], " \t\r\n")
	}
	return clean
}

func isPendingStatusPrefix(tail string) bool {
	const (
		pDone    = "<iridium:done"
		pWorking = "<iridium:working"
		pButton  = "<button"
		pAt      = "<at"
	)
	if strings.HasPrefix(pDone, tail) || strings.HasPrefix(tail, pDone) || strings.HasPrefix(pWorking, tail) || strings.HasPrefix(tail, pWorking) {
		return true
	}
	if strings.HasPrefix(pButton, tail) || strings.HasPrefix(tail, pButton) {
		return true
	}
	if strings.HasPrefix(pAt, tail) {
		return true
	}
	if strings.HasPrefix(tail, pAt) && !strings.Contains(tail, ">") {
		// Unclosed <at ...> still streaming (may carry wait="...").
		return true
	}
	return false
}

func inOpenCode(s string) bool {
	var fenceChar byte
	fenceLen := 0
	inCode := 0
	atLineStart := true
	for i := 0; i < len(s); {
		if atLineStart && inCode == 0 {
			j := i
			for j < len(s) && j-i < 3 && s[j] == ' ' {
				j++
			}
			if j < len(s) && (s[j] == '`' || s[j] == '~') {
				ch := s[j]
				k := j
				for k < len(s) && s[k] == ch {
					k++
				}
				runLen := k - j
				if fenceLen == 0 && runLen >= 3 {
					fenceChar, fenceLen = ch, runLen
					nl := strings.IndexByte(s[i:], '\n')
					if nl < 0 {
						return true
					}
					i += nl + 1
					atLineStart = true
					continue
				}
				if fenceLen > 0 && ch == fenceChar && runLen >= fenceLen {
					rest := s[k:]
					nl := strings.IndexByte(rest, '\n')
					tail := rest
					if nl >= 0 {
						tail = rest[:nl]
					}
					if strings.TrimSpace(tail) == "" {
						fenceChar, fenceLen = 0, 0
						if nl < 0 {
							return false
						}
						i = k + nl + 1
						atLineStart = true
						continue
					}
				}
			}
		}
		if fenceLen > 0 {
			nl := strings.IndexByte(s[i:], '\n')
			if nl < 0 {
				return true
			}
			i += nl + 1
			atLineStart = true
			continue
		}
		if s[i] == '`' {
			k := i
			for k < len(s) && s[k] == '`' {
				k++
			}
			runLen := k - i
			if inCode == 0 {
				inCode = runLen
			} else if inCode == runLen {
				inCode = 0
			}
			i = k
			atLineStart = false
			continue
		}
		atLineStart = s[i] == '\n'
		i++
	}
	return fenceLen > 0 || inCode > 0
}
