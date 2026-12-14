package satori

import (
	"reflect"
	"testing"
)

func TestExtractStatus(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name      string
		in        string
		wantClean string
		want      TurnStatus
	}{
		{
			name:      "plain text",
			in:        "hello world",
			wantClean: "hello world",
			want:      TurnStatus{},
		},
		{
			name:      "plain at without wait is untouched",
			in:        `Hi <at name="kumo"/>, check this.`,
			wantClean: `Hi <at name="kumo"/>, check this.`,
			want:      TurnStatus{},
		},
		{
			name:      "done on own line",
			in:        "All fixed.\n<iridium:done/>",
			wantClean: "All fixed.",
			want:      TurnStatus{Has: true},
		},
		{
			name:      "working on own line",
			in:        "Two subagents are on it.\n<iridium:working/>",
			wantClean: "Two subagents are on it.",
			want:      TurnStatus{Has: true, Working: true},
		},
		{
			name:      "standalone at wait stripped",
			in:        "Please pick A or B.\n<at name=\"kumo\" wait=\"确认方案 A 还是 B\"/>",
			wantClean: "Please pick A or B.",
			want: TurnStatus{
				Has:  true,
				Need: "确认方案 A 还是 B",
				Waits: []WaitTarget{
					{Name: "kumo", Wait: "确认方案 A 还是 B"},
				},
			},
		},
		{
			name:      "trailing at wait after sentence boundary stripped",
			in:        `后端接口好了。<at name="Beta" wait="做前端"/>`,
			wantClean: "后端接口好了。",
			want: TurnStatus{
				Has:  true,
				Need: "做前端",
				Waits: []WaitTarget{
					{Name: "Beta", Wait: "做前端"},
				},
			},
		},
		{
			name:      "inline at wait keeps clean at in prose",
			in:        `改好了，<at name="kumo" platform="local" wait="确认方案"/> 看下。`,
			wantClean: `改好了，<at name="kumo" platform="local"/> 看下。`,
			want: TurnStatus{
				Has:  true,
				Need: "确认方案",
				Waits: []WaitTarget{
					{Name: "kumo", Platform: "local", HasPlatform: true, Wait: "确认方案"},
				},
			},
		},
		{
			name:      "nameless at wait stripped",
			in:        "还差这一步。\n<at wait=\"确认上线\"/>",
			wantClean: "还差这一步。",
			want: TurnStatus{
				Has:  true,
				Need: "确认上线",
				Waits: []WaitTarget{
					{Wait: "确认上线"},
				},
			},
		},
		{
			name:      "multiple standalone wait tags on same line",
			in:        "两边都看下：\n<at name=\"kumo\" wait=\"确认方案\"/> <at name=\"Riku\" platform=\"starfx\" wait=\"确认方案\"/>",
			wantClean: "两边都看下：",
			want: TurnStatus{
				Has:  true,
				Need: "确认方案",
				Waits: []WaitTarget{
					{Name: "kumo", Wait: "确认方案"},
					{Name: "Riku", Platform: "starfx", HasPlatform: true, Wait: "确认方案"},
				},
			},
		},
		{
			name:      "pure tag produces empty clean text",
			in:        "<iridium:done/>",
			wantClean: "",
			want:      TurnStatus{Has: true},
		},
		{
			name:      "legacy iridium:need is removed and ignored",
			in:        "Done\n<iridium:need>old</iridium:need>",
			wantClean: "Done\n<iridium:need>old</iridium:need>",
			want:      TurnStatus{},
		},
		{
			name:      "ignored in inline code and fenced code",
			in:        "Use `<at name=\"kumo\" wait=\"fake\"/>` or:\n```xml\n<iridium:done/>\n<button type=\"send\">no</button>\n```\nDone!\n<at name=\"kumo\" wait=\"等待确认\"/>",
			wantClean: "Use `<at name=\"kumo\" wait=\"fake\"/>` or:\n```xml\n<iridium:done/>\n<button type=\"send\">no</button>\n```\nDone!",
			want: TurnStatus{
				Has:  true,
				Need: "等待确认",
				Waits: []WaitTarget{
					{Name: "kumo", Wait: "等待确认"},
				},
			},
		},
		{
			name:      "wait overrides done",
			in:        "Part 1\n<at name=\"kumo\" wait=\"确认权限\"/>\nPart 2\n<iridium:done/>",
			wantClean: "Part 1\nPart 2",
			want: TurnStatus{
				Has:  true,
				Need: "确认权限",
				Waits: []WaitTarget{
					{Name: "kumo", Wait: "确认权限"},
				},
			},
		},
		{
			name: "buttons send and secret extracted up to 4 and invalid types ignored",
			in: "选一个方案，或者填入凭证：\n" +
				`<button type="send" text="按方案 A 执行">方案 A</button>` + "\n" +
				`<button type="send">方案 B</button>` + "\n" +
				`<button type="secret" name="CF_API_TOKEN" note="部署 Cloudflare">填入 CF Token</button>` + "\n" +
				`<button type="input">不应解析</button>` + "\n" +
				`<button type="send">按钮 4</button>` + "\n" +
				`<button type="send">按钮 5 超限丢弃</button>` + "\n" +
				`<at name="kumo" wait="确认方案"/>`,
			wantClean: "选一个方案，或者填入凭证：\n<button type=\"input\">不应解析</button>",
			want: TurnStatus{
				Has:  true,
				Need: "确认方案",
				Waits: []WaitTarget{
					{Name: "kumo", Wait: "确认方案"},
				},
				Buttons: []ReplyButton{
					{Type: "send", Label: "方案 A", Text: "按方案 A 执行"},
					{Type: "send", Label: "方案 B", Text: "方案 B"},
					{Type: "secret", Label: "填入 CF Token", Name: "CF_API_TOKEN", Note: "部署 Cloudflare"},
					{Type: "send", Label: "按钮 4", Text: "按钮 4"},
				},
			},
		},
		{
			name:      "code only has no status",
			in:        "```xml\n<at name=\"kumo\" wait=\"inside fence\"/>\n```",
			wantClean: "```xml\n<at name=\"kumo\" wait=\"inside fence\"/>\n```",
			want:      TurnStatus{},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			clean, st := ExtractStatus(tc.in)
			if clean != tc.wantClean || !reflect.DeepEqual(st, tc.want) {
				t.Fatalf("ExtractStatus(%q)\n got: %q, %+v\nwant: %q, %+v", tc.in, clean, st, tc.wantClean, tc.want)
			}
		})
	}
}

func TestStripPendingStatusTail(t *testing.T) {
	t.Parallel()
	if got := StripPendingStatusTail("Hello\n<irid"); got != "Hello" {
		t.Fatalf("partial done prefix: %q", got)
	}
	if got := StripPendingStatusTail("Hello\n<button type=\"send\">选"); got != "Hello" {
		t.Fatalf("partial button: %q", got)
	}
	if got := StripPendingStatusTail("Hello\n<at name=\"kumo\" wait=\"确认"); got != "Hello" {
		t.Fatalf("unclosed at wait: %q", got)
	}
	if got := StripPendingStatusTail("```xml\n<at name=\"kumo\" wait=\"open"); got != "```xml\n<at name=\"kumo\" wait=\"open" {
		t.Fatalf("inside fence should stay: %q", got)
	}
	if got := StripPendingStatusTail("Use `<at name=\"kumo\" wait="); got != "Use `<at name=\"kumo\" wait=" {
		t.Fatalf("inside inline code should stay: %q", got)
	}
	if got := StripPendingStatusTail("Hello\n<iridium:work"); got != "Hello" {
		t.Fatalf("partial working: %q", got)
	}
	if got := StripPendingStatusTail("a < b"); got != "a < b" {
		t.Fatalf("normal lt should stay: %q", got)
	}
}

// _data.text's words as content (wordsContent), read as sendOne reads them (atsKept, Plain): a
// status tag on a line of its own stays there, so it is stripped from the words; a line break
// around a mention is kept.
func TestWordsContentKeepsBreaks(t *testing.T) {
	t.Parallel()
	words := func(text string) string { return Plain(atsKept(Parse(wordsContent(text))), nil) }
	clean, st := ExtractStatus(words("交给你 look\n<at name=\"Beta\" wait=\"x\"/>"))
	if clean != "交给你 look" || len(st.Waits) != 1 || st.Waits[0].Name != "Beta" {
		t.Fatalf("status: %q %+v", clean, st)
	}
	if got := words("a\n<at name=\"b\"/> c <d>\n"); got != "a\n<at name=\"b\"/> c <d>" {
		t.Fatalf("a mention after a line: %q", got)
	}
	if got := wordsContent("no <mention>\n"); got != "no &lt;mention&gt;\n" {
		t.Fatalf("no mention: %q", got)
	}
}
