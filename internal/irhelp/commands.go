package irhelp

// Each admin command's -h / --help (kumo #76): how it is written, what it does step by step, and
// a few examples. In the language of the command's own messages.
var commands = map[string]string{
	"master": `usage: ir master [<login>]
  The Master of this Iridium: Admin[Bash], and no other Admin removes or changes it.
  No login: who it is now. A login (its name or <node>/<login>): that one from now on; only a
  person at this machine's own terminal sets it.
examples:
  ir master              who is Master now
  ir master kumo         kumo is Master
`,
	"public": `用法：ir public [cloudflare [--host <地址>] | url <地址> | off]
  本机的公网地址。开着：地址、方式、状态和一次性本机链接。关着：先问方式，再按步骤开通
  （cloudflared、授权、子域名、隧道、外网检查），每步一行；出错停在那一步，再跑一次接着做。
  开、关、换方式由本机 Master 或 Admin[Bash] 本人在终端里做；这台 Iridium 自己网页里的终端只能看。
例子：
  ir public                                    看状态；关着时按步骤开通
  ir public cloudflare --host ir.example.com   经 Cloudflare 隧道，用这个地址
  ir public url https://ir.example.com         自己的地址（反向代理、Tailscale Funnel 等）
  ir public off                                关闭（不能经公网地址本身）
`,
	"run": `用法：ir run [--secret 名,…] -- 命令 参数…
  带凭据跑一条命令：参数里的 {{名}} 换成值，{{file:名}} 换成存着值的临时文件（命令结束就删）；
  用到的凭据也按名字放进环境变量。输出里的值打码，退出码照命令。
  凭据按它的名单：不在名单上的回合，每次要它的 Master 或 Admin 批。
例子：
  ir run -- git push https://x:{{GITHUB_TOKEN}}@github.com/kumo/foo
  ir run --secret NPM_TOKEN -- npm publish
  ir run -- curl -H "Authorization: Bearer {{API_KEY}}" https://api.example.com
`,
	"github": `usage: ir github [credential get|store|erase | gh …]
  The GitHub logins bound here, * the one this turn uses. What an agent's git and gh run
  through (Iridium puts them in its environment): git's credential helper, and gh as the person
  the turn is for. IR_GITHUB_USER=<member> asks for another's.
examples:
  ir github                    the bound logins, * this turn's
  ir github gh pr list         gh as this turn's person
`,
	"login": `usage: ir login [<address>] [--as <name>] | ir login link <login>
  No address: this terminal as a login of this Iridium (till then ir here speaks as no one);
  --as picks one. An address: this terminal logged in at that Iridium: open the page it prints
  on a device logged in there and pick the number it shows.
  link: a one-time link (10 minutes) that logs one more device in as <login>; it needs the
  public address, and a person at this machine's own terminal (not this Iridium's web terminal).
examples:
  ir login                          this terminal as a login here
  ir login ir.example.com           this terminal at another Iridium
  ir login link kumo                a device link for kumo
`,
	"logout": `usage: ir logout [<address>]
  No address: this terminal as no one here again. An address: its login there ended.
examples:
  ir logout
  ir logout ir.example.com
`,
	"start": `usage: ir start [--headless] [--no-server]
  ir as this computer's service (at login too): the binary placed, the service written and
  started (again), then its window unless --headless. --no-server: no Iridium of its own here,
  only the ones it joins.
examples:
  ir start                 the service and the window
  ir start --headless      the service alone (a server)
`,
	"stop": `usage: ir stop
  The service stopped and taken away; the settings, the binary and the state kept.
examples:
  ir stop
`,
	"status": `usage: ir status
  The version, the service, and what runs here.
examples:
  ir status
`,
	"server": `usage: ir server on|off
  This computer's own Iridium on or off; the service follows at once.
examples:
  ir server off            joins only, no Iridium of its own
  ir server on
`,
	"serve": `usage: ir serve [--no-server]
  What ir start runs, in this terminal, till it closes.
examples:
  ir serve
`,
	"app": `usage: ir app
  Iridium's window (the desktop app); one open already comes forward.
examples:
  ir app
`,
	"computer": `usage: ir computer join <address> [--name <name>] [--roots a,b] [--no-shell] [--proxy] | ls | leave <address>
  join: connect this machine to that Iridium as a Lite Bash connection (files and shell only): it
  prints a code, a person there allows it; --name its name there (default: the host name),
  --roots the folders it gives, --no-shell no command lines, --proxy its updates through that
  Iridium. ls: the Iridiums joined. leave: not joined there any more.
examples:
  ir computer join ir.example.com
  ir computer join ir.example.com --name mac --roots ~/code
  ir computer ls
  ir computer leave ir.example.com
`,
	"icu": `用法：icu（可视化电脑控制，macOS 或 Linux X11）
  仅支持本机或 Link 节点（host@<node>）内置的原生 cu；不支持轻量 Bash 连接。
  用 script 传入一条或多行命令。先用 windows 查看窗口，再用 shot --window ID 截图。找不到窗口时用 windows --all 查看屏幕外窗口。
  按截图标记或千分比坐标操作，例如 click A2、scroll %650,500 --dy -6。用 zoom A 放大查看。
  默认 input="window"，用虚拟指针操作窗口。macOS 需要辅助功能权限。
  Linux 需在 X11 或 VNC 会话中运行，设置 DISPLAY 和 XAUTHORITY。部分应用会忽略窗口事件。
  确认窗口输入无效后，可在单次调用指定 input="system" 接管系统鼠标和键盘（命令行 --input system）。
  每次操作后核对截图，避免重复提交。请勿强制激活应用。
  本机命令和参数见 ir cu --help。
`,
}

// Command is admin command name's help, "" none.
func Command(name string) string { return commands[name] }

// Wants: args (after a command's name) ask for its help: -h or --help before any "--".
func Wants(args []string) bool {
	for _, a := range args {
		switch a {
		case "--":
			return false
		case "-h", "--help":
			return true
		}
	}
	return false
}
