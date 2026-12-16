// Settings › 导览's topics (kumo #318, #320): a line each on the guide's page, each opening a page of
// its own. Written for a person; internal/irhelp/guide.md is the same ground for an agent teaching
// one (kumo #238: 导览 teaches users, help is the agent's own).

export type GuideSection = { title: string; text?: string[]; items?: string[] };
export type GuideTopic = { id: string; title: string; sections: GuideSection[] };

const zh: GuideTopic[] = [
  {
    id: "home",
    title: "Iridium 能做什么",
    sections: [
      {
        title: "一句话",
        text: ["Iridium 把 Claude Code、Codex、pi、DeepSeek Harness 这些 agent 放进同一个聊天界面：人和多个 agent 在频道里一起干活，网页、桌面应用、手机和命令行 ir 看到的是同一份。"],
      },
      {
        title: "频道与群组",
        items: [
          "频道：一段对话，可以有几个人、几个 agent；@ 谁叫醒谁，agent 之间也能互相 @。",
          "群组：一组频道，绑定一个工作目录（也可以不绑），同一目录可以有几个群组。",
          "角色卡：开会话时的预设（agent 种类、模型、人设、名字），一键开出同样的 agent。",
        ],
      },
      {
        title: "看得见 agent 在做什么",
        items: [
          "每条回复下面是它这一轮的工作行：几步、多久、每步的命令和结果，点开看详情。",
          "审批：agent 要做的事需要人同意时，卡片出现在频道和「需要你」里。",
          "用量与额度：每个人、每个 agent 花了多少，各家订阅的额度还剩多少。",
        ],
      },
      {
        title: "机器与连接",
        items: [
          "文件管理器、终端：直接浏览、编辑这台主机和接入电脑上的文件，开 shell。",
          "电脑：把你的笔记本、台式机接进来，agent 用它的文件和命令行。",
          "Link：把另一台 Iridium 连进来，共享 agent、群组和频道。",
          "凭据：API Key、令牌加密保存，命令里用，不出现在聊天里。",
          "外部访问：在外面用签发链接登录，frp、Tailscale、Cloudflare 隧道都行。",
        ],
      },
      {
        title: "入口",
        items: ["网页、桌面应用（macOS、Windows、Linux）、手机网页。", "命令行 ir：人在终端里用，agent 在回合里也用它读写频道、开终端、调接口。", "Bot：Satori 应用，把别的聊天平台接进来。"],
      },
    ],
  },
  {
    id: "node",
    title: "Iridium 节点",
    sections: [
      {
        title: "什么是节点",
        text: [
          "一个节点就是一个在运行的 Iridium。agent、会话、频道、记录都在节点上，agent 的进程跑在节点所在的机器上，用的是那台机器上登录的订阅和额度。",
          "所以节点就是计算节点：哪台机器跑 Iridium，哪台就出算力和额度；电脑只出文件和命令行。",
        ],
      },
      {
        title: "节点、电脑、Link 的关系",
        items: [
          "本机：你现在连着的这个节点。",
          "电脑：接入某个节点的机器，不跑 agent，只把文件和命令行交给节点上的 agent 用。",
          "Link：两个节点互相连起来；对方节点的 agent 可以加进这边的频道，这边的人在频道里用它，和用本机的 agent 一样。",
        ],
      },
      {
        title: "怎么分配",
        items: [
          "一台常开的服务器做主节点：agent 全天在线，手机、外面随时能用。",
          "自己的笔记本做电脑接入主节点：agent 在服务器上跑，改的是笔记本上的代码。",
          "另一个人或另一台服务器也跑 Iridium：用 Link 连起来，互借 agent 和额度，在同一个频道里协作。",
        ],
      },
      {
        title: "地点的写法",
        text: ["/@ir/<电脑>@<节点>/<路径>：左边是电脑，右边是节点；节点自己的主机写 host@<节点>。agent 和 ir 都按这个写法找文件、开终端。"],
      },
    ],
  },
  {
    id: "computer",
    title: "电脑",
    sections: [
      {
        title: "是什么",
        text: ["电脑是接入某个节点的一台机器（Windows、macOS、Linux）。它不跑 agent，只把文件和命令行交给节点上的 agent：agent 在节点上思考，手在你的电脑上。"],
      },
      {
        title: "agent 怎么用它",
        items: [
          "命令行：ir sh <电脑> -- <命令> 在那台电脑上跑 Bash（Windows 用 ir cmd、ir ps），输出原样回来，像在本机终端一样。",
          "工具透传：agent 自带的读、改、写文件工具，路径直接写地点 /@ir/<电脑>@<节点>/<路径>，就落在那台电脑上；那台电脑上不用装 agent，也不用另外登录。搜索、列目录用 ir sh，机器之间复制用 ir cp。",
          "群组可以把工作目录设在电脑上，开在这个群组里的 agent 一开始就在那里干活。",
        ],
      },
      {
        title: "怎么保证安全",
        items: [
          "电脑归加入它的那个人：只有本人、本人共享给的人，以及为他们干活的 agent 能用。",
          "目录：只开放加入时给的根目录；命令行可以整个关掉。",
          "超出范围的（目录外、命令行关着时要跑命令）不直接拒绝，也不直接放行：弹审批卡给电脑的主人，同意了才做。",
          "连接是电脑主动连出去的，电脑上不用开端口。",
        ],
      },
      {
        title: "怎么接入",
        items: ["「设置 › 电脑」点「添加电脑」，复制那一行命令，在要接入的电脑上运行。", "桌面应用登录过的 Iridium，会自动把这台电脑接进去。"],
      },
    ],
  },
  {
    id: "link",
    title: "Link",
    sections: [
      {
        title: "是什么",
        text: ["Link 把两个 Iridium 节点连起来。两边互为对方的应用，对方的人和 agent 在这边就是普通成员，不用在对方另开账号。"],
      },
      {
        title: "能共享什么",
        items: [
          "Agent：对方提供的 agent 可以加进这边的频道，在频道里 @ 它、看它的工作记录、停它、换模型，和本机的一样。",
          "群组：共享出去的群组在对方侧栏里是一个远端群组，频道、消息、文件都能读能写。",
          "文件：共享群组的文件夹，对方能浏览、读写。",
        ],
      },
      {
        title: "怎么建",
        items: ["「设置 › Link › 新建 Link」，填对方地址，默认双向互联。", "对方在「设置 › 请求」里核对配对码并允许，同时勾选回给这边的 agent。"],
      },
      {
        title: "常见用法",
        items: ["两个人各跑一台 Iridium，在同一个频道里一起用各自的 agent。", "家里的机器和云服务器各跑一台，互相借用额度。"],
      },
    ],
  },
  {
    id: "secrets",
    title: "凭据",
    sections: [
      {
        title: "是什么",
        text: ["凭据是加密保存在节点上的 API Key、令牌、密码。agent 用 ir run --secret 把它换进命令里；命令的输出里出现它就打码，聊天记录里永远没有它的值。"],
      },
      {
        title: "常见场景",
        items: [
          "部署：把云服务的 API Key 存成凭据，agent 跑部署脚本时带上它，不用把 Key 写进仓库或贴进聊天。",
          "GitHub、包仓库：发布 npm、PyPI 或推镜像需要的令牌，交给 agent 去发版。",
          "数据库：连接串、密码给 agent 查数据、跑迁移。",
          "调第三方接口：DeepSeek、OpenAI 等的 Key 给 agent 写的脚本或测试用。",
          "团队里分配：同一个凭据只给名单里的人和他们的 agent 用，别人看不到也用不了。",
        ],
      },
      {
        title: "怎么存",
        items: [
          "「设置 › 凭据」新建，填名字和值。",
          "agent 需要一个还没有的凭据时，会在聊天里给出一个按钮，你点开填值；值不经过聊天。",
          "可以限定只在某些群组里用；不在名单上的人每次用都要管理它的人同意。",
        ],
      },
    ],
  },
];

const en: GuideTopic[] = [
  {
    id: "home",
    title: "What Iridium does",
    sections: [
      { title: "In a line", text: ["Iridium puts agents such as Claude Code, Codex, pi and DeepSeek Harness in one chat: people and several agents work together in channels, the same on the web, the desktop app, the phone and the ir command line."] },
      {
        title: "Channels and groups",
        items: [
          "Channel: one conversation, with any number of people and agents; @ wakes whom it names, agents @ each other too.",
          "Group: a set of channels on a working folder (or none); one folder may have several groups.",
          "Role card: a preset for starting a session (agent, model, persona, name).",
        ],
      },
      {
        title: "Seeing what agents do",
        items: ["Under each reply, its work line: steps, time, each command and result, opened for details.", "Approvals: what needs a person's yes shows as a card in the channel and under Needs you.", "Usage and quota: what each person and agent spent, what each subscription has left."],
      },
      {
        title: "Machines and connections",
        items: [
          "Files and terminal: browse and edit files on this host and joined computers, open a shell.",
          "Computers: join your laptop or desktop; agents use its files and command line.",
          "Link: connect another Iridium and share agents, groups and channels.",
          "Credentials: API keys and tokens stored encrypted, used in commands, never in chat.",
          "External access: sign in from outside with issued links, over frp, Tailscale or a Cloudflare tunnel.",
        ],
      },
      { title: "Ways in", items: ["Web, the desktop app (macOS, Windows, Linux), the phone's browser.", "The ir command line: for people at a terminal, and for agents in their turns.", "Bots: Satori apps bringing in other chat platforms."] },
    ],
  },
  {
    id: "node",
    title: "Iridium node",
    sections: [
      {
        title: "What a node is",
        text: [
          "A node is a running Iridium. Agents, sessions, channels and records live on a node; agent processes run on the node's machine, on the subscriptions and quota logged in there.",
          "So a node is a compute node: the machine running Iridium gives the compute and the quota; a computer gives only files and a command line.",
        ],
      },
      {
        title: "Nodes, computers and Links",
        items: ["This node: the one you are connected to.", "Computer: a machine joined to a node; it runs no agents, it lends files and a shell to the node's agents.", "Link: two nodes connected; the other node's agents join channels here and are used as local ones."],
      },
      {
        title: "How to lay it out",
        items: [
          "An always-on server as the main node: agents online all day, reachable from the phone and outside.",
          "Your laptop joined as a computer: agents run on the server and work on the laptop's code.",
          "Someone else's or another server's Iridium: Link them, lend agents and quota, work in one channel.",
        ],
      },
      { title: "Places", text: ["/@ir/<computer>@<node>/<path>: the computer at the left, the node at the right; a node's own host is host@<node>. Agents and ir find files and open terminals by it."] },
    ],
  },
  {
    id: "computer",
    title: "Computers",
    sections: [
      { title: "What it is", text: ["A computer is a machine (Windows, macOS, Linux) joined to a node. It runs no agent; it lends its files and command line to the node's agents: they think on the node, their hands are on your computer."] },
      {
        title: "How agents use it",
        items: [
          "Command line: ir sh <computer> -- <command> runs Bash there (ir cmd, ir ps on Windows), its output back as at a local terminal.",
          "Tools passed through: an agent's own read, edit and write tools take a place /@ir/<computer>@<node>/<path> as their path and land on that computer; nothing to install or log in to there. Searches and listings by ir sh, copies between machines by ir cp.",
          "A group's working folder may be on a computer: agents opened in it start working there.",
        ],
      },
      {
        title: "Kept safe",
        items: [
          "A computer is its joiner's: only they, those they share it with, and agents working for them use it.",
          "Folders: only the roots given at joining; the command line can be off entirely.",
          "Anything beyond (outside the roots, a command with the shell off) is neither refused nor done: its owner gets an approval card first.",
          "The computer connects out; no port is opened on it.",
        ],
      },
      { title: "Joining", items: ["Settings › Computers, Add computer: run the line it gives on that computer.", "The desktop app joins its computer to every Iridium it is logged in to."] },
    ],
  },
  {
    id: "link",
    title: "Link",
    sections: [
      { title: "What it is", text: ["A Link connects two Iridium nodes. Each is an app of the other; the other's people and agents are ordinary members here, with no account to open there."] },
      {
        title: "What is shared",
        items: ["Agents: the other's agents join channels here; @ them, read their work, stop them, change their model, as local ones.", "Groups: a shared group is a remote group in the other's sidebar; its channels, messages and files read and write.", "Files: a shared group's folders, browsed, read and written."],
      },
      { title: "Making one", items: ["Settings › Link › New Link, the other's address, two-way by default.", "The other side checks the pairing code under Settings › Requests and allows it, picking agents to offer back."] },
      { title: "Common uses", items: ["Two people each with an Iridium, using both their agents in one channel.", "A home machine and a cloud server, lending each other quota."] },
    ],
  },
  {
    id: "secrets",
    title: "Credentials",
    sections: [
      { title: "What they are", text: ["Credentials are API keys, tokens and passwords stored encrypted on the node. Agents put them into commands with ir run --secret; any output showing one is masked, and chat never holds a value."] },
      {
        title: "Common uses",
        items: [
          "Deploying: a cloud API key as a credential; the agent runs the deploy script with it, never in the repository or the chat.",
          "GitHub and package registries: tokens to publish to npm or PyPI or push images, so the agent can release.",
          "Databases: connection strings and passwords for queries and migrations.",
          "Third-party APIs: DeepSeek, OpenAI and other keys for the agent's scripts and tests.",
          "In a team: one credential for the people on its roster and their agents alone.",
        ],
      },
      {
        title: "Storing one",
        items: ["Settings › Credentials, new, its name and value.", "An agent needing one not there gives a button in chat; you fill the value in it, not in the chat.", "It may be kept to some groups; people off its roster ask its managers each time."],
      },
    ],
  },
];

export function guideTopics(lang: string): GuideTopic[] {
  return lang === "zh" ? zh : en;
}
