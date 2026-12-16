package cli

import (
	"bufio"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"

	"github.com/kumoSleeping/iridium/internal/api"
)

// publicCmd is ir public (docs/public.md "命令行"):
//
//	ir public                          show status; when off, ask how to enable
//	ir public on [--origin <url>] [--listen-all]
//	                                   enable external access (issued-link login) directly
//	ir public listen <local|all>       switch TCP listen between 127.0.0.1 and 0.0.0.0 live
//	ir public url <address>            enable external access with an explicit http/https origin
//	ir public cloudflare [--host <h>]  optional Cloudflare Tunnel add-on (keeps 127.0.0.1)
//	ir public off                      disable external access (and remove Cloudflare tunnel if any)
//
// Looking is anyone's; turning it on or off the host's Master or an Admin[Bash], or an agent in a
// turn of theirs (the daemon decides); choosing how, without arguments, at a terminal.
func publicCmd(e adminEnv, args []string, stdout, stderr io.Writer) int {
	var flowReq *api.StartPublic
	var setReq *api.SetPublic
	keepOrigin := false // ir public on without --origin: the address there stays
	off := false
	switch {
	case len(args) == 0:
	case len(args) == 1 && args[0] == "off":
		off = true
	case args[0] == "on":
		on := true
		r := api.SetPublic{Enabled: &on}
		keepOrigin = true
		for i := 1; i < len(args); i++ {
			switch args[i] {
			case "--listen-all", "-listen-all":
				all := true
				r.ListenAll = &all
			case "--origin", "-origin":
				if i+1 >= len(args) {
					fmt.Fprintln(stderr, "用法：ir public on [--origin <地址>] [--listen-all]")
					return 2
				}
				i++
				r.Origin, keepOrigin = args[i], false
			default:
				fmt.Fprintln(stderr, "用法：ir public on [--origin <地址>] [--listen-all]")
				return 2
			}
		}
		setReq = &r
	case args[0] == "listen" && len(args) == 2 && (args[1] == "local" || args[1] == "all" || args[1] == "127.0.0.1" || args[1] == "0.0.0.0"):
		all := args[1] == "all" || args[1] == "0.0.0.0"
		setReq = &api.SetPublic{ListenAll: &all}
	case len(args) == 2 && (args[0] == "--host" || args[0] == "-host"): // iridium install -public
		flowReq = &api.StartPublic{Method: "cloudflare", Host: args[1]}
	case args[0] == "cloudflare" && len(args) == 1:
		flowReq = &api.StartPublic{Method: "cloudflare"}
	case args[0] == "cloudflare" && len(args) == 3 && (args[1] == "--host" || args[1] == "-host"):
		flowReq = &api.StartPublic{Method: "cloudflare", Host: args[2]}
	case args[0] == "url" && len(args) == 2:
		on := true
		raw := strings.TrimSpace(args[1])
		if !strings.Contains(raw, "://") {
			raw = "https://" + raw
		}
		setReq = &api.SetPublic{Enabled: &on, Origin: raw}
	default:
		fmt.Fprintln(stderr, "用法：ir public | ir public on [--origin <地址>] [--listen-all] | ir public listen <local|all> | ir public url <地址> | ir public cloudflare [--host <地址>] | ir public off")
		return 2
	}
	var st api.PublicState
	if _, err := e.call("GET", "/v1/internal/public", nil, &st); err != nil {
		return failed(stderr, "public", err)
	}
	if keepOrigin {
		setReq.Origin = st.Origin
	}
	person := e.tty && !e.agent
	if len(args) == 0 && st.Enabled {
		printPublic(stdout, st)
		// This machine's browser: a link of its own, once, for a while (docs/public.md "本机窗口").
		var lw api.LocalWindow
		if !e.agent {
			if _, err := e.call("POST", "/v1/internal/public/local", nil, &lw); err == nil {
				fmt.Fprintf(stdout, "本机  %s（%s 前有效，用一次）\n", lw.Link, time.UnixMilli(lw.Expires).Format("15:04"))
			}
		}
		return 0
	}
	if len(args) == 0 && !person {
		printPublic(stderr, st)
		fmt.Fprintln(stderr, "选方式要在终端里跑 ir public；或直接 ir public on | url <地址> | cloudflare | off。")
		return 2
	}
	in := bufio.NewReader(e.stdin)
	switch {
	case off:
		if _, err := e.call("DELETE", "/v1/internal/public", nil, nil); err != nil {
			// Fallback when the daemon has no Cloudflare flow configured.
			disabled := false
			if _, err2 := e.call("PUT", "/v1/internal/public", api.SetPublic{Enabled: &disabled}, nil); err2 != nil {
				return failed(stderr, "public", err)
			}
		}
		fmt.Fprintln(stdout, "外部访问：关")
		return 0
	case setReq != nil:
		var next api.PublicState
		if _, err := e.call("PUT", "/v1/internal/public", setReq, &next); err != nil {
			return failed(stderr, "public", err)
		}
		printPublic(stdout, next)
		if next.Enabled {
			fmt.Fprintln(stdout, "签发  ir invite")
		}
		return 0
	case flowReq != nil:
		if _, err := e.call("POST", "/v1/internal/public/flow", flowReq, nil); err != nil {
			return failed(stderr, "public", err)
		}
	case st.Flow.Running:
	case st.Flow.Method != "":
		// Begun before and stopped: on from there.
		if _, err := e.call("POST", "/v1/internal/public/flow/retry", nil, nil); err != nil {
			return failed(stderr, "public", err)
		}
	default:
		fmt.Fprint(stdout, "方式\n  1  开启外部访问       签发链接登录（适配 frp / 反代 / 网卡直连，无需域名或 HTTPS）\n  2  Cloudflare Tunnel  免公网 IP，自动配置 HTTPS 域名（保持 127.0.0.1 监听）\n  3  指定公网地址       填写已有 http:// 或 https:// 地址并开启\n选择 [1]: ")
		pick := line(in)
		switch pick {
		case "", "1":
			on := true
			var next api.PublicState
			if _, err := e.call("PUT", "/v1/internal/public", api.SetPublic{Enabled: &on}, &next); err != nil {
				return failed(stderr, "public", err)
			}
			printPublic(stdout, next)
			fmt.Fprintln(stdout, "签发  ir invite")
			return 0
		case "3":
			fmt.Fprintf(stdout, "本机  %s\n地址（http:// 或 https://）: ", st.Flow.Local)
			raw := line(in)
			if raw != "" && !strings.Contains(raw, "://") {
				raw = "https://" + raw
			}
			on := true
			var next api.PublicState
			if _, err := e.call("PUT", "/v1/internal/public", api.SetPublic{Enabled: &on, Origin: raw}, &next); err != nil {
				return failed(stderr, "public", err)
			}
			printPublic(stdout, next)
			fmt.Fprintln(stdout, "签发  ir invite")
			return 0
		default:
			r := &api.StartPublic{Method: "cloudflare"}
			if _, err := e.call("POST", "/v1/internal/public/flow", r, nil); err != nil {
				return failed(stderr, "public", err)
			}
		}
	}
	return e.followPublic(in, stdout, stderr)
}

func line(in *bufio.Reader) string {
	s, _ := in.ReadString('\n')
	return strings.TrimSpace(s)
}

var stepName = map[string]string{"cloudflared": "cloudflared", "login": "授权", "host": "子域名", "tunnel": "隧道", "check": "外网检查"}

var noteWords = map[string]string{"running": "运行中", "checking": "检查中 %s 秒", "download_failed": "下载失败", "unauthorized": "未授权",
	"no_domain": "读不到域名", "dns_taken": "已有 DNS 记录", "bad_name": "只用字母、数字和 -", "error": "出错", "not_address": "不是地址",
	"not_https": "不是 HTTPS", "timeout": "超时", "unreachable": "不可达 %s", "not_this": "不是这台 Iridium", "not_outside": "无法区分外网请求", "forwarded_unmarked": "转发未标明来源"}

var noteCode = regexp.MustCompile(`^([a-z_]+)(?: (\d+))?$`)

// noteText is a step's note in words (the web page's noteText).
func noteText(n string) string {
	m := noteCode.FindStringSubmatch(n)
	if m == nil {
		return n
	}
	w, ok := noteWords[m[1]]
	if !ok {
		return n
	}
	if strings.Contains(w, "%s") {
		return fmt.Sprintf(w, m[2])
	}
	return w
}

// followPublic shows the steps as the daemon does them, a line each (the one at work rewritten
// in place), asks the subdomain when it is asked, and ends when the run does.
func (e adminEnv) followPublic(in *bufio.Reader, stdout, stderr io.Writer) int {
	shown := map[string]string{}
	link, live := "", "" // the link shown; the line being rewritten
	for {
		var st api.PublicState
		if _, err := e.call("GET", "/v1/internal/public", nil, &st); err != nil {
			return failed(stderr, "public", err)
		}
		f := st.Flow
		for _, s := range f.Steps {
			text := fmt.Sprintf("%-12s %s", stepName[s.Key], noteText(s.Note))
			switch s.State {
			case "run":
				if text != live {
					fmt.Fprintf(stdout, "\r\033[K… %s", text)
					live = text
				}
			case "done", "fail":
				if shown[s.Key] != s.State+text {
					mark := "✓"
					if s.State == "fail" {
						mark = "✗"
					}
					fmt.Fprintf(stdout, "\r\033[K%s %s\n", mark, text)
					shown[s.Key], live = s.State+text, ""
				}
			}
		}
		if f.Link != "" && f.Link != link {
			fmt.Fprintf(stdout, "\r\033[K  在浏览器里打开，登录 Cloudflare、选域名：\n  %s\n", f.Link)
			link, live = f.Link, ""
		}
		if f.Ask != "" {
			fmt.Fprintf(stdout, "\r\033[K子域名（.%s）[%s]: ", f.Domain, f.Ask)
			a := line(in)
			if a == "" {
				a = f.Ask
			}
			delete(shown, "host")
			if _, err := e.call("POST", "/v1/internal/public/flow/answer", api.PublicAnswer{Host: a}, nil); err != nil {
				return failed(stderr, "public", err)
			}
			live = ""
			continue
		}
		if !f.Running {
			if live != "" {
				fmt.Fprintln(stdout)
			}
			if f.Done && st.Origin != "" {
				fmt.Fprintf(stdout, "公网访问  %s\n邀请      ir invite\n", st.Origin)
				return 0
			}
			fmt.Fprintln(stderr, "停在出错的那一步；再跑 ir public 接着做。")
			return 1
		}
		time.Sleep(400 * time.Millisecond)
	}
}

// printPublic says external access, where the daemon listens, the address and the tunnel.
func printPublic(w io.Writer, st api.PublicState) {
	state := "关"
	if st.Enabled {
		state = "开（签发链接登录）"
	}
	fmt.Fprintf(w, "外部访问  %s\n", state)
	if st.Listen != "" {
		if st.ListenAll {
			fmt.Fprintf(w, "监听      %s\n", st.Listen)
		} else {
			fmt.Fprintf(w, "监听      %s（仅本机）\n", st.Listen)
		}
	}
	if st.Origin != "" {
		fmt.Fprintf(w, "地址      %s\n", st.Origin)
	}
	if st.Method == "cloudflare" || st.Tunnel {
		ts := "已断开"
		if st.Tunnel {
			ts = "运行中"
		}
		fmt.Fprintf(w, "穿透      Cloudflare（%s）\n", ts)
	}
}
