// Settings › 导览's handbook content (kumo #318, #320, #324, #336, #361, #394, #396, #398):
// written purely for users. Agents read internal/irhelp/guide.md via `ir api help guide`.

export type GuideChapterId = "home" | "setup" | "node" | "computer" | "link" | "secrets";
export type GuideScenarioId = "q-share" | "q-where" | "q-computer" | "q-multiagent" | "q-remote" | "q-secrets";
export type GuideTopicId = GuideChapterId | GuideScenarioId;

export type GuidePoint = {
  title: string;
  detail: string;
  tag?: string;
};

export type GuideCallout = {
  code: string;
  note: string;
};

export type GuideSection = {
  title: string;
  text?: string[];
  points?: GuidePoint[];
  callouts?: GuideCallout[];
};

export type GuideActionTarget = "ir" | "computers" | "new:link" | "secrets" | "members";

export type GuideAction = {
  target: GuideActionTarget;
  label: string;
};

export type GuideTopic = {
  id: GuideTopicId;
  title: string;
  tag: string;
  summary: string;
  highlights?: string[];
  lead: string;
  sections: GuideSection[];
  actions?: GuideAction[];
  related?: GuideChapterId;
};

export type GuideCompareRow = {
  dim: string;
  computer: string;
  link: string;
};

export type GuideContent = {
  definition: string;
  bridge: string;
  scenarios: GuideTopic[];
  chapters: GuideTopic[];
  compare: GuideCompareRow[];
};

const zh: GuideContent = {
  definition:
    "支持 多位用户 × 多个计算节点 × 多台跨平台电脑 × 多种 Harness 真实 Agent × 多个 Guild / Channel × 任意设备浏览器随时接入——从本地终端到远端节点、从桌面端到手机浏览器，全维度协同收束进同一套 IM 界面。",
  bridge: "如果这一段看着有点专业，可以先挑一个你最关心的问题，直接看对应的那一部分：",
  scenarios: [
    {
      id: "q-share",
      title: "刚上手，怎么把 Iridium 分享给朋友一起用？",
      tag: "场景指引",
      summary: "发签发链接邀朋友直接登录，或把双方的节点用 Link 连起来。",
      lead: "取决于朋友自己有没有部署 Iridium：没有就配好公网访问发登录链接，有就用 Link 双向互联。",
      related: "setup",
      actions: [
        { target: "ir", label: "前往「设置 › Iridium」配置公网访问" },
        { target: "members", label: "前往「设置 › 成员」生成邀请链接" },
        { target: "new:link", label: "新建 Link（双方都有节点）" },
      ],
      sections: [
        {
          title: "情况一：朋友没有装 Iridium（最常见）",
          points: [
            {
              title: "第一步：让外网能访问你的节点",
              tag: "ir public",
              detail: "在「设置 › Iridium › 公网访问」或终端运行 ir public，按网络条件设好公网地址或监听 0.0.0.0（没有公网 IP 直接选 Cloudflare 隧道即可）。",
            },
            {
              title: "第二步：生成签发链接发给朋友",
              tag: "ir invite",
              detail: "在「设置 › 成员 › 邀请」或终端运行 ir invite 创建邀请链接。你可以选择把对方设为「信任成员」（看到全部频道），或设为仅能访问指定群组的「基础成员」，互不打扰。",
            },
          ],
        },
        {
          title: "情况二：朋友自己也装了 Iridium",
          points: [
            {
              title: "直接建一条双向 Link",
              detail: "在「设置 › Link › 新建 Link」填对方节点地址，对方核对配对码并同意后，双方各自保留自己的节点、订阅与额度，同时在共享群组和频道里互相协作，无需再开额外账号。",
            },
          ],
        },
      ],
    },
    {
      id: "q-where",
      title: "已经做好共享准备，朋友该在哪里打开和使用 Iridium？",
      tag: "场景指引",
      summary: "浏览器点开链接就能用，也支持手机主屏、桌面应用和对方自己的节点。",
      lead: "共享准备好后，朋友不用折腾命令行，直接用浏览器、手机或桌面应用就能进入同一个工作空间。",
      related: "home",
      actions: [{ target: "members", label: "前往「设置 › 成员」管理邀请" }],
      sections: [
        {
          title: "几种进入方式",
          points: [
            {
              title: "浏览器直接打开签发链接（最快捷）",
              detail: "把你生成的签发链接发给朋友，对方在电脑或手机浏览器里点开、起个名字即可进入频道聊天与 @ Agent，无需安装任何软件。如果你配置了 https 域名，对方还可以在「设置 › 自己」里绑定通行密钥（Passkey），之后免输链接直接登录。",
            },
            {
              title: "桌面应用或手机主屏幕",
              detail: "朋友也可以安装 macOS / Windows / Linux 桌面应用添加你的节点地址，或在手机浏览器里把网页「添加到主屏幕」，获得更接近原生应用的体验；桌面应用登录的同时还能自动把对方设备接入为「电脑」。",
            },
            {
              title: "通过 Link 共享时：留在对方自己的 Iridium",
              detail: "如果你们是用 Link 互联的，朋友不用换地址——直接在自己平时打开的 Iridium 侧栏里就能看到共享过来的远端群组，点进去就能一起对话和调用 Agent。",
            },
          ],
        },
      ],
    },
    {
      id: "q-computer",
      title: "想让 Iridium 操作自己的电脑，该如何设置？",
      tag: "场景指引",
      summary: "把电脑接入节点，通过读写工具透传与远程终端，像操作本机一样安全协作。",
      lead: "无论是自己还是被邀请的朋友，都可以把常用电脑接进节点；电脑上不用装 Agent，也不用另外登录模型账号。",
      related: "computer",
      actions: [{ target: "computers", label: "前往「设置 › 电脑」添加电脑" }],
      sections: [
        {
          title: "三步接好一台电脑",
          points: [
            {
              title: "第一步：获取接入命令（或直接登录桌面应用）",
              detail: "在「设置 › 电脑」点「添加电脑」，选择要开放的目录权限并复制那一行命令，在要接入的电脑终端里运行即可。如果这台电脑本身装了 Iridium 桌面应用并登录了当前节点，它会自动接入。",
            },
            {
              title: "第二步：在群组里直接开干",
              detail: "新建或编辑群组时可以把工作目录直接选到这台电脑上；或者在任意频道里直接让 Agent 操作 /@ir/<电脑>@<节点>/<路径>。",
            },
            {
              title: "第三步：像原生一样的读写与终端体验",
              tag: "工具透传 + ir sh",
              detail: "Agent 自带的读、改、写文件工具会直接透传到这台电脑（带哈希校验与原子落盘防冲突），执行命令则走 ir sh（Windows 走 ir cmd / ir ps），体验和在本地跑 Agent 一致。",
            },
          ],
        },
        {
          title: "为什么不用担心安全",
          points: [
            {
              title: "只归接入账号自己管理",
              detail: "朋友接入的电脑只归对方自己，只有接入账号自己、对方显式共享的成员以及为其干活的 Agent 才能访问。",
            },
            {
              title: "授权目录 + 终端独立开关 + 越界审批",
              detail: "只开放授权过的根目录，命令行可随时单独关闭；一旦出现越界路径或关闭终端时的执行请求，会先弹审批卡给电脑归属账号确认。并且电脑主动出站连接节点，本机无需开任何端口。",
            },
          ],
        },
      ],
    },
    {
      id: "q-multiagent",
      title: "如何把两台电脑 / 服务器上的 Agent 放进同一个群组协作？",
      tag: "场景指引",
      summary: "用 Link 把两个计算节点连起来，在一个频道里同时拉入双方 Agent 协同干活。",
      lead: "先判断另一台机器是不是独立跑着 Agent：如果两台机器都各自运行 Iridium 和模型订阅，用 Link 互联后就能把两边 Agent 拉进同一个频道。",
      related: "link",
      actions: [
        { target: "new:link", label: "新建 Link 连接另一台节点" },
        { target: "computers", label: "另一台不跑 Agent？前往「设置 › 电脑」" },
      ],
      sections: [
        {
          title: "两台都跑 Agent：用 Link 合群",
          points: [
            {
              title: "第一步：建立双向 Link",
              detail: "在「设置 › Link › 新建 Link」填另一台 Iridium 节点的地址（默认开启双向互联）。另一台节点在「设置 › 请求」里核对配对码并同意，同时勾选要共享出来的 Agent（也可顺带共享群组）。",
            },
            {
              title: "第二步：把对方节点的 Agent 拉进同一个频道",
              detail: "打开群组里的任意频道，点顶栏的「+」（或空频道卡片），切到对方节点那一栏，把对方的 Agent 邀请进来。",
            },
            {
              title: "第三步：同频道分工接力",
              detail: "加入后，对方服务器上的 Agent 和本机 Agent 一样是频道成员——可以分别 @ 点名、让它们互相 @ 配合、随时查看工作行、切换模型或中断回合，各自消耗所在节点的算力与额度。",
            },
          ],
        },
        {
          title: "如果另一台机器只是放代码、不单独跑 Agent",
          text: ["这种情况不需要装两套 Iridium 服务端：直接把另一台机器接入为「电脑」，用主节点上的 Agent 跨机器读写代码与跑命令即可。"],
        },
      ],
    },
    {
      id: "q-remote",
      title: "出门在外，怎么用手机连回家里或服务器上的 Iridium？",
      tag: "场景指引",
      summary: "常驻后台运行，用 Cloudflare 隧道、frp / Tailscale 或公网 IP 安全接入。",
      lead: "把 Iridium 跑在常开的主机或云服务器上，配好公网地址或监听 0.0.0.0，再签发一次登录链接，就能随时在手机浏览器里继续工作。",
      related: "setup",
      actions: [{ target: "ir", label: "前往「设置 › Iridium」配置公网访问" }],
      sections: [
        {
          title: "推荐搭配",
          points: [
            {
              title: "先启动后台常驻服务",
              tag: "ir start --headless",
              detail: "在服务器或常开主机上跑 ir start --headless（带桌面环境直接 ir start），默认只在 127.0.0.1 监听（端口从 7650 起取第一个空闲的）。",
            },
            {
              title: "按网络条件选一种暴露方式",
              detail: "没有公网 IP 直接跑 ir public cloudflare 一键建托管隧道；已有本机 frpc、Nginx/Caddy 或 tailscale serve/funnel 则保持默认监听并运行 ir public url <地址>（https 域名支持通行密钥）；有公网 IP 或局域网直连则运行 ir public listen all 监听 0.0.0.0。",
            },
            {
              title: "手机打开签发链接登录",
              tag: "ir invite",
              detail: "运行 ir invite 拿到登录链接在手机浏览器打开即可；配了 https 域名还可绑定通行密钥并添加到手机主屏，服务更新重启时也会无缝衔接不断连。",
            },
          ],
        },
      ],
    },
    {
      id: "q-secrets",
      title: "想让 Agent 帮我部署或调接口，API Key 怎么给才安全？",
      tag: "场景指引",
      summary: "加密托管在凭据库中，执行时按需注入并自动打码，明文绝不出现在聊天里。",
      lead: "永远不需要把 Token、密码或 API Key 直接粘贴进聊天框——用「凭据」交给 Agent，既好用又不泄露。",
      related: "secrets",
      actions: [{ target: "secrets", label: "前往「设置 › 凭据」管理凭据" }],
      sections: [
        {
          title: "正确用法",
          points: [
            {
              title: "方式一：提前在「设置 › 凭据」新建",
              detail: "填好名称（如 GITHUB_TOKEN、CF_API_TOKEN）与明文值，还可限定仅在特定群组生效以及允许使用的成员名单。",
            },
            {
              title: "方式二：点 Agent 在聊天里发出的安全填报按钮",
              detail: "当 Agent 执行部署、发版或测试时缺少某个凭据，会直接在频道里给你弹出安全填报按钮；点开填写后直接加密落盘到节点，明文不会经过聊天消息。",
            },
            {
              title: "执行时自动注入与输出脱敏",
              tag: "ir run --secret",
              detail: "Agent 通过 ir run --secret 把凭据注入命令环境，如果命令输出里不小心打印了密钥明文，系统会自动打码后再回传。",
            },
          ],
        },
      ],
    },
  ],
  chapters: [
    {
      id: "home",
      title: "Iridium 能做什么",
      tag: "功能全景",
      summary: "频道协作、角色卡、工作行追踪、文件与终端、公网访问与多端入口。",
      lead: "把不同平台的编程 Agent 放进同一套频道、工作目录与权限体系中协同工作，过程全程透明、状态多端实时同步。",
      sections: [
        {
          title: "频道、群组与角色卡",
          points: [
            {
              title: "频道协作",
              detail: "一个频道可容纳多位成员与多个 Agent；@ 即可精准唤醒对应成员，Agent 之间也可以互相 @ 分工接力。",
            },
            {
              title: "群组与目录",
              detail: "群组用于组织一组主题频道，可绑定本机或已接入电脑的工作目录（同一目录可建多个群组，也可不绑目录）。",
            },
            {
              title: "角色卡预设",
              detail: "把 Agent 种类、模型、思考强度、头像与系统设定保存为角色卡，新建会话或邀请时一键复用。",
            },
          ],
        },
        {
          title: "过程可见、边界可控",
          points: [
            {
              title: "工作行追踪",
              detail: "每条回复下方记录本轮执行的步骤数、耗时、命令与结果，点开即可回溯每一步细节。",
            },
            {
              title: "审批与「需要你」",
              detail: "涉及越界目录、关闭的终端或高权限动作时，审批卡会出现在频道与「需要你」中，确认后才继续执行。",
            },
            {
              title: "用量与额度",
              detail: "按成员与 Agent 统计 Token 消耗，同时呈现各平台订阅窗口的剩余额度。",
            },
          ],
        },
        {
          title: "跨设备与安全能力",
          points: [
            {
              title: "内置文件与终端",
              detail: "直接浏览、编辑本机主机及已接入电脑的文件，并随时打开交互式终端。",
            },
            {
              title: "电脑与 Link",
              detail: "把常用电脑接进当前节点，或用 Link 连接另一台 Iridium 节点，在同频道跨设备、跨节点协作。",
            },
            {
              title: "凭据与公网访问",
              detail: "凭据加密保存、按需注入命令且永不落入聊天；外部访问支持签发链接登录与通行密钥，兼容 Cloudflare 隧道、frp 与 Tailscale。",
            },
          ],
        },
        {
          title: "多端入口",
          points: [
            {
              title: "网页、桌面与手机端",
              detail: "支持浏览器、macOS / Windows / Linux 桌面应用以及竖屏移动端，实时查看同一份对话与状态。",
            },
            {
              title: "命令行 ir",
              detail: "可在终端里直接使用，同时也是 Agent 在回合内读写频道、执行远端命令与调用接口的工具。",
            },
            {
              title: "Bot 接入",
              detail: "通过 Satori 应用协议将外部聊天平台接入当前节点。",
            },
          ],
        },
      ],
    },
    {
      id: "setup",
      title: "启动与公网访问",
      tag: "命令行与外网",
      summary: "命令行装好后的启动与状态管理，以及从外网安全访问本机节点的配置方式。",
      highlights: ["ir start", "ir public", "Cloudflare / 反代 / 签发链接"],
      lead: "命令行安装完成后，只需一条命令即可拉起常驻服务；需要从手机或外部网络访问时，再按网络条件设公网地址或监听 0.0.0.0，并生成登录链接。",
      actions: [{ target: "ir", label: "前往「设置 › Iridium」配置公网访问" }],
      sections: [
        {
          title: "装好后如何启动",
          text: ["默认情况下，Iridium 作为用户级常驻服务在后台运行，仅监听本机 http://127.0.0.1（端口从 7650 起取第一个空闲的），避免未经配置就暴露到公网。"],
          callouts: [
            { code: "ir start", note: "注册并启动常驻服务；有图形界面时同时打开桌面窗口" },
            { code: "ir start --headless", note: "仅运行后台节点服务，不开桌面窗口（适合云服务器或 SSH 环境）" },
            { code: "ir start --no-server", note: "不起本机节点，只作为「电脑」保持与其他 Iridium 的接入" },
            { code: "ir status", note: "查看版本号、服务运行状态、监听地址与已接入节点" },
            { code: "ir stop", note: "停止并移除常驻服务（保留所有配置与会话数据）" },
          ],
        },
        {
          title: "如何配置到外网访问",
          text: [
            "填了公网地址，或监听 0.0.0.0，除这台机器自己的窗口外都要用签发链接登录；两样都没设，只有本机能用。按网络条件选一种：",
          ],
          points: [
            {
              title: "Cloudflare 隧道（无公网 IP 推荐）",
              tag: "ir public cloudflare",
              detail:
                "运行后会自动下载 cloudflared、打开浏览器授权域名、创建隧道与 DNS，并在连通检查通过后填好公网地址。流量经隧道转发到 127.0.0.1，无需切 0.0.0.0；也可在「设置 › Iridium › 公网访问」展开 Cloudflare 隧道逐步完成。",
            },
            {
              title: "本机反代、frp 或 Tailscale",
              tag: "ir public url <地址>",
              detail:
                "本机运行的 Nginx / Caddy、frpc，或 tailscale serve / funnel 都会把流量转到本机的 127.0.0.1，监听不用改，填上外面访问用的地址即可；是 https 域名时还能绑通行密钥。",
            },
            {
              title: "公网 IP、局域网直连或跨机器反代",
              tag: "ir public listen all",
              detail:
                "直接访问 http://<IP>:<端口>、经 tailnet IP（100.x）直连，或由另一台机器反向代理进来时，监听改成 0.0.0.0，当场生效、无需重启。",
            },
          ],
          callouts: [
            { code: "ir public", note: "只有本机时交互引导选择方案；否则查看当前状态与一次性本机链接" },
            { code: "ir public cloudflare [--host ir.example.com]", note: "一键配置托管的 Cloudflare 隧道，填好公网地址" },
            { code: "ir public url https://ir.example.com", note: "设置公网地址（https 域名支持绑定通行密钥）" },
            { code: "ir public listen local|all", note: "监听 127.0.0.1 或 0.0.0.0，端口不变" },
            { code: "ir public off", note: "清掉公网地址；若使用了 Cloudflare 隧道会一并停用并清理 DNS 记录；监听不变" },
          ],
        },
        {
          title: "外部登录与本机免登",
          points: [
            {
              title: "签发外部登录链接",
              tag: "ir invite",
              detail: "设了公网地址或监听 0.0.0.0 后，外部浏览器访问会自动进入登录页。运行 ir invite（或在「设置 › 成员 › 邀请」）生成签发链接，在手机或外网浏览器打开即可登录；绑定 https 域名后还可登记通行密钥。",
            },
            {
              title: "本机窗口继续免登",
              tag: "ir public",
              detail: "桌面应用会自动携带本机凭证直接进入。若已对外开放、又想用其他本机浏览器或 ssh -L 端口转发免登进入，在这台机器运行 ir public，打开打印出的「本机」一次性链接即可（2 分钟有效、用完失效）。",
            },
          ],
        },
      ],
    },
    {
      id: "node",
      title: "Iridium 节点",
      tag: "计算节点",
      summary: "运行 Agent、承载订阅与额度的核心服务端，负责会话、频道、角色卡与凭据。",
      highlights: ["算力与额度归属", "地点 host@<节点>"],
      lead: "每个运行中的 Iridium 实例都是一台独立的计算节点：Agent 在哪里运行、消耗哪里的模型订阅与额度，就由节点决定。",
      actions: [{ target: "ir", label: "前往「设置 › Iridium」" }],
      sections: [
        {
          title: "什么是计算节点",
          text: [
            "节点是实际运行 Iridium 服务端的机器。所有 Agent 进程都在节点上启动与执行，使用的是这台机器上登录的订阅账号、API 额度与本地算力；会话记录、频道、角色卡、权限名单与凭据也由节点统一托管。",
            "理解 Iridium 的关键在于「算力与工作区分离」：节点提供算力、调度和额度，而电脑只提供文件目录与命令行环境，两者不必在同一台机器上。",
          ],
        },
        {
          title: "节点、电脑与 Link 的分工",
          points: [
            {
              title: "当前节点（本机）",
              detail: "当前连接的这台 Iridium 服务端，负责驱动本机所有 Agent 并管理成员、群组与凭据。",
            },
            {
              title: "电脑（Computer）",
              detail: "挂载到节点的远程工作环境，本身不跑 Agent，只把授权目录与命令行交给节点上的 Agent 操作。",
            },
            {
              title: "Link（节点互联）",
              detail: "把另一台独立节点连入协作网络；对方节点提供的 Agent 可直接加进这边频道，调用体验与本机一致。",
            },
          ],
        },
        {
          title: "常见部署方式",
          points: [
            {
              title: "常驻服务器做主节点 + 笔记本做电脑",
              detail: "云服务器 24 小时运行 Iridium，随时从手机或外部接入；日常笔记本以「电脑」身份接入，让云端 Agent 直接修改本地代码。",
            },
            {
              title: "多节点 Link 协同",
              detail: "不同机器或不同团队成员各自运行节点，通过 Link 互借 Agent、角色卡与订阅额度，在同一个频道里配合工作。",
            },
          ],
        },
        {
          title: "统一地点表示法",
          text: ["节点与电脑上的路径统一写作「地点」，Agent 的读写工具与 ir 命令行均按这一格式定位目标机器："],
          callouts: [
            { code: "/@ir/<电脑>@<节点>/<路径>", note: "指向指定节点下某台电脑上的目录或文件" },
            { code: "/@ir/host@<节点>/<路径>", note: "指向节点本身所在主机上的路径（Windows 盘符写作 /C/...）" },
          ],
        },
      ],
    },
    {
      id: "computer",
      title: "电脑",
      tag: "远程工作环境",
      summary: "把常用电脑接入节点，借助读写工具透传与远程 Bash，像操作本机一样安全使用另一台电脑。",
      highlights: ["授权目录读写", "读写工具透传", "远程终端"],
      lead: "电脑是接入节点的远程工作环境（macOS / Windows / Linux）。它不运行 Agent 进程，而是把目录与终端安全交给节点上的 Agent：思考在节点，动手在电脑。",
      actions: [{ target: "computers", label: "前往「设置 › 电脑」" }],
      sections: [
        {
          title: "像原生一样使用：工具透传与远程 Bash",
          points: [
            {
              title: "读写工具透传",
              tag: "/@ir/...",
              detail:
                "Agent 调用自带的读、改、写文件工具时，只需把路径写成 /@ir/<电脑>@<节点>/<路径>，Iridium 会将操作透明转发到目标电脑，并在写回时校验文件哈希、原子替换以防覆盖并发改动。目标电脑无需安装 Agent，也无需重复登录账号。",
            },
            {
              title: "远程终端执行",
              tag: "ir sh",
              detail:
                "通过 ir sh 在目标电脑上直接运行 Bash 命令（Windows 支持 ir cmd 与 ir ps），标准输出与退出码原样回传，搜索、构建、测试体验与在本地终端一致；跨机器传输文件使用 ir cp。",
            },
            {
              title: "群组目录直绑",
              detail: "群组可直接将工作目录设在已接入的电脑上，该群组里打开的 Agent 默认就在这台电脑的目录下开展工作。",
            },
          ],
          callouts: [
            { code: "/@ir/<电脑>@<节点>/<路径>", note: "单文件读 / 改 / 写工具直接透传到目标电脑" },
            { code: "ir sh <电脑>@<节点> -- <命令>", note: "在目标电脑执行 Bash、检索目录或运行测试（Windows 用 ir cmd / ir ps）" },
            { code: "ir cp <来源> <目标>", note: "在节点与电脑之间复制文件" },
          ],
        },
        {
          title: "安全边界如何保障",
          points: [
            {
              title: "归属与名单隔离",
              detail: "电脑归接入账号所有，仅自己、显式加入共享名单的成员，以及为这些成员工作的 Agent 可以访问。",
            },
            {
              title: "授权根目录与终端开关",
              detail: "仅开放接入时指定的根目录；远程命令行可随时单独关闭，仅保留文件读写。",
            },
            {
              title: "越界动作弹出审批",
              detail: "访问授权目录以外的路径，或在终端关闭时尝试执行命令，既不会静默放行也不必硬性中断，而是弹出审批卡经确认后再执行。",
            },
            {
              title: "主动出站，无需开端口",
              detail: "由电脑主动向节点建立连接，本机无需公网 IP，也不必在防火墙暴露任何端口。",
            },
          ],
        },
        {
          title: "接入方式",
          points: [
            {
              title: "命令行一键接入",
              detail: "在「设置 › 电脑」点击「添加电脑」，复制接入命令到目标电脑运行即可。",
            },
            {
              title: "桌面应用自动接入",
              detail: "使用 Iridium 桌面应用登录过的节点，会自动把当前设备作为电脑接入。",
            },
          ],
        },
      ],
    },
    {
      id: "link",
      title: "Link",
      tag: "跨节点互联",
      summary: "连接另一台独立运行的 Iridium 节点，跨节点共享 Agent、角色卡、群组频道与文件。",
      highlights: ["双向互联", "跨节点共享 Agent", "互借额度"],
      lead: "Link 把两台独立运行的 Iridium 节点连在一起。对方节点上的成员与 Agent 直接作为协作方进入当前界面，无需在对方节点重新注册账号。",
      actions: [{ target: "new:link", label: "新建 Link" }],
      sections: [
        {
          title: "可以共享什么",
          points: [
            {
              title: "Agent 与角色卡",
              detail: "对方共享的 Agent 与角色卡可直接邀请进本地频道，@ 唤醒、查看工作行、中断或切换模型均与本机一致。",
            },
            {
              title: "群组与频道",
              detail: "共享出的群组会作为远端群组出现在对方侧栏，双方成员在同一个频道里读写消息、协同推进任务。",
            },
            {
              title: "工作目录文件",
              detail: "共享群组绑定的文件夹可被对端浏览与读写，遵循各自节点的权限名单。",
            },
          ],
        },
        {
          title: "双向互联与单向共享",
          points: [
            {
              title: "双向互联（推荐）",
              detail: "在「设置 › Link › 新建 Link」填入对方地址后默认开启双向互联；对方在「设置 › 请求」核对配对码并勾选回享资源，建立后双方可在同频道双向协作。",
            },
            {
              title: "单向共享",
              detail: "仅将选定的本机 Agent 或群组单方面提供给对端使用，不向对端索取资源，也无需对方额外审批。",
            },
          ],
        },
        {
          title: "常见协作场景",
          points: [
            {
              title: "团队跨节点协作",
              detail: "不同成员各自维护自己的 Iridium 节点与模型订阅，通过 Link 接入同一个项目频道，同时调用各自擅长的 Agent。",
            },
            {
              title: "多台主机互借算力与额度",
              detail: "家里主力机与云服务器各自运行节点，按需互相调用对方节点上的模型与订阅额度。",
            },
          ],
        },
      ],
    },
    {
      id: "secrets",
      title: "凭据",
      tag: "加密密钥",
      summary: "加密托管 API Key、发布令牌与密码，执行命令时按需注入并自动打码，明文永不进入聊天。",
      highlights: ["ir run 注入", "输出自动脱敏", "名单与群组隔离"],
      lead: "凭据是加密保存在节点上的敏感密钥。Agent 执行命令时按名调用，输出中若出现明文会被自动打码，聊天记录里永远不留存真实值。",
      actions: [{ target: "secrets", label: "前往「设置 › 凭据」" }],
      sections: [
        {
          title: "工作原理",
          text: [
            "密钥明文仅加密存储在节点本地。需要调用时，Agent 通过 ir run --secret 将凭据注入子进程环境变量，命令输出经过脱敏过滤后再回传，避免密钥泄露到对话上下文或日志中。",
          ],
          callouts: [{ code: "ir run --secret <名称> -- <命令>", note: "执行命令时按需注入凭据，输出中出现明文自动打码" }],
        },
        {
          title: "常见使用场景",
          points: [
            {
              title: "服务部署与云资源运维",
              detail: "托管云厂商 API Key、Cloudflare Token 或部署私钥，让 Agent 直接跑构建与发布脚本，密钥不写进代码库，也不必贴进聊天。",
            },
            {
              title: "发版与包仓库推送",
              detail: "托管 GitHub Token、npm / PyPI 或容器镜像仓库令牌，由 Agent 完成打标签、发版与推送制品。",
            },
            {
              title: "数据库排查与迁移",
              detail: "托管数据库连接串或账号密码，让 Agent 安全执行只读查询、数据校验或结构迁移。",
            },
            {
              title: "第三方接口联调与测试",
              detail: "托管 DeepSeek、OpenAI、对象存储或支付测试环境 Key，供 Agent 编写脚本与跑集成测试时调用。",
            },
            {
              title: "团队按名单与群组共享",
              detail: "同一份凭据可限定仅在指定群组内生效，并配置可用成员名单；名单内成员及其 Agent 可直接使用，名单外无法看到明文，调用需经管理者审批。",
            },
          ],
        },
        {
          title: "如何录入",
          points: [
            {
              title: "设置页直接新建",
              detail: "在「设置 › 凭据」新建条目，填写名称、明文值，并按需配置允许的群组与成员名单。",
            },
            {
              title: "聊天中安全填报",
              detail: "当 Agent 需要某个尚未录入的凭据时，会在频道里给出填报按钮；点开后直接加密写入节点，明文不经过聊天消息。",
            },
          ],
        },
      ],
    },
  ],
  compare: [
    { dim: "定位", computer: "挂载到当前节点的远程工作机（不跑 Agent）", link: "连接另一台独立运行的 Iridium 节点" },
    { dim: "能力", computer: "授权目录读写 + 读写工具透传 + 远程终端", link: "共享 Agent、角色卡、群组频道与文件" },
    { dim: "算力", computer: "消耗当前节点的 Agent、订阅与额度", link: "消耗对方节点的 Agent、订阅与额度" },
    { dim: "场景", computer: "云端节点安全操作本地电脑里的代码与环境", link: "团队跨节点协作、多台主机互借额度" },
  ],
};

const en: GuideContent = {
  definition:
    "Multiple users × multiple compute nodes × cross-platform computers × real multi-harness agents × multiple Guilds / Channels × instant access from any browser—bringing local terminals, remote nodes, desktop apps and mobile browsers into one shared IM workspace.",
  bridge: "If that sounds dense at first glance, pick what you want to do right now and jump straight to the matching part:",
  scenarios: [
    {
      id: "q-share",
      title: "New to Iridium—how do I share it with a friend?",
      tag: "Scenario",
      summary: "Send an invite link to your node, or connect two nodes with a two-way Link.",
      lead: "It depends on whether your friend already runs Iridium: if not, configure public access and send an invite link; if they do, connect both nodes with a Link.",
      related: "setup",
      actions: [
        { target: "ir", label: "Open Settings › Iridium for public access" },
        { target: "members", label: "Open Settings › Members to create an invite" },
        { target: "new:link", label: "New Link (both run Iridium)" },
      ],
      sections: [
        {
          title: "Option 1: Your friend does not run Iridium (most common)",
          points: [
            {
              title: "Step 1: Make your node reachable",
              tag: "ir public",
              detail: "Set a public address or listen on 0.0.0.0 under Settings › Iridium › Public access, or run ir public in a terminal (pick Cloudflare Tunnel if you have no public IP).",
            },
            {
              title: "Step 2: Send an invite link",
              tag: "ir invite",
              detail: "Create an invite under Settings › Members › Invite or with ir invite. Choose a trusted member (full workspace) or a basic member limited to specific groups.",
            },
          ],
        },
        {
          title: "Option 2: Your friend runs their own Iridium",
          points: [
            {
              title: "Create a two-way Link",
              detail: "Go to Settings › Link › New Link and enter their node URL. Once they verify the pairing code, both sides keep their own subscriptions and quota while collaborating in shared channels.",
            },
          ],
        },
      ],
    },
    {
      id: "q-where",
      title: "Sharing is ready—where does my friend open and use Iridium?",
      tag: "Scenario",
      summary: "Any browser via the invite link, the desktop app, phone home screen, or their own node.",
      lead: "No CLI setup needed on their side—your friend can jump in from a browser, phone, desktop app, or their own linked Iridium.",
      related: "home",
      actions: [{ target: "members", label: "Open Settings › Members" }],
      sections: [
        {
          title: "Ways your friend can join",
          points: [
            {
              title: "Open the invite link in any browser (fastest)",
              detail: "Send the issued link; they open it on desktop or mobile, pick a display name, and join right away. If you configured an https domain, they can also register a passkey under Settings › Me for instant sign-in next time.",
            },
            {
              title: "Desktop app or mobile home screen",
              detail: "They can install the macOS / Windows / Linux desktop app and add your server URL, or add the web page to their phone's home screen. Signing in via the desktop app also auto-attaches their machine as a computer.",
            },
            {
              title: "Over a Link: stay in their own Iridium",
              detail: "With a Link, shared groups appear directly in their own Iridium sidebar as remote groups—no second URL or extra account needed.",
            },
          ],
        },
      ],
    },
    {
      id: "q-computer",
      title: "How do I let Iridium safely work on my (or my friend's) own computer?",
      tag: "Scenario",
      summary: "Attach the machine as a Computer for native-feel file tool passthrough and remote Bash.",
      lead: "Any signed-in member can attach their own macOS, Windows or Linux computer to the node—no agent install or model login required on that computer.",
      related: "computer",
      actions: [{ target: "computers", label: "Open Settings › Computers" }],
      sections: [
        {
          title: "Three steps to connect",
          points: [
            {
              title: "Step 1: Run the one-line connect command (or sign in via desktop app)",
              detail: "Open Settings › Computers, click Add computer, choose the folders to expose, and run the command on that machine. Signing in with the desktop app connects it automatically.",
            },
            {
              title: "Step 2: Work in a group or by place path",
              detail: "Bind a group's working folder directly to that computer, or ask an agent in any channel to work on /@ir/<computer>@<node>/<path>.",
            },
            {
              title: "Step 3: Native-feel edits and terminal",
              tag: "Passthrough + ir sh",
              detail: "The agent's read, edit and write tools pass straight through with SHA-256 atomic commit checks, while ir sh (ir cmd / ir ps on Windows) runs shell commands remotely.",
            },
          ],
        },
        {
          title: "Built-in safety boundaries",
          points: [
            {
              title: "Owned by whoever attached it",
              detail: "A computer belongs strictly to the account that joined it; only that account, members they explicitly share it with, and agents acting for them can use it.",
            },
            {
              title: "Root folders, shell toggle & out-of-scope approval",
              detail: "Only granted folders are accessible and remote shell can be turned off completely. Out-of-scope requests trigger an approval card to the computer's owner, and the machine connects outbound with zero open ports.",
            },
          ],
        },
      ],
    },
    {
      id: "q-multiagent",
      title: "How do I put agents from two computers or servers into the same group?",
      tag: "Scenario",
      summary: "Connect two compute nodes via Link and invite both sides' agents into one channel.",
      lead: "First check whether both machines run their own agents: if both run Iridium with their own subscriptions, connect them via Link and invite both agents into the same channel.",
      related: "link",
      actions: [
        { target: "new:link", label: "New Link to another node" },
        { target: "computers", label: "Only need files/shell there? Open Computers" },
      ],
      sections: [
        {
          title: "Both machines run agents: connect with Link",
          points: [
            {
              title: "Step 1: Create a two-way Link",
              detail: "Open Settings › Link › New Link and enter the peer node's address. The peer confirms the pairing code under Settings › Requests and selects which agents (and optionally groups) to share.",
            },
            {
              title: "Step 2: Invite the peer's agent into your channel",
              detail: "Open any channel in the group, press + in the top bar (or pick from the empty channel hand), switch to the peer node tab, and invite its agent.",
            },
            {
              title: "Step 3: Collaborate side by side",
              detail: "Remote agents behave like local members: @ them directly, let them @ each other, inspect work lines, switch models or stop turns—each using its own node's compute and quota.",
            },
          ],
        },
        {
          title: "What if the second machine only holds code?",
          text: ["Skip running a second Iridium server: attach that machine as a Computer so your main node's agents can edit its files and run commands remotely."],
        },
      ],
    },
    {
      id: "q-remote",
      title: "How do I reach my home or server Iridium from my phone on the go?",
      tag: "Scenario",
      summary: "Run headless in the background and expose safely via Cloudflare Tunnel, proxy/frp/Tailscale or IP.",
      lead: "Keep Iridium running on an always-on host or server, set a public address or listen on 0.0.0.0, and sign in once from your phone browser.",
      related: "setup",
      actions: [{ target: "ir", label: "Open Settings › Iridium for public access" }],
      sections: [
        {
          title: "Recommended setup",
          points: [
            {
              title: "Start the background service",
              tag: "ir start --headless",
              detail: "Run ir start --headless on a server (or ir start on a desktop machine). By default it listens only on 127.0.0.1 (the first free port from 7650).",
            },
            {
              title: "Pick an exposure method",
              detail: "No public IP: run ir public cloudflare for a managed tunnel. Local frpc, Nginx/Caddy or tailscale serve/funnel: keep localhost listening and run ir public url <address> (https allows passkeys). Direct public IP or LAN: run ir public listen all for 0.0.0.0.",
            },
            {
              title: "Sign in on your phone",
              tag: "ir invite",
              detail: "Run ir invite, open the link on your phone, optionally bind a passkey on https domains, and add it to your home screen. Updates hand off sockets cleanly without dropping your connection.",
            },
          ],
        },
      ],
    },
    {
      id: "q-secrets",
      title: "How do I safely give agents API keys or deploy tokens?",
      tag: "Scenario",
      summary: "Store them encrypted as Credentials so commands inject them and mask output automatically.",
      lead: "Never paste tokens or passwords into chat—store them as Credentials so agents can use them without exposing raw values.",
      related: "secrets",
      actions: [{ target: "secrets", label: "Open Settings › Credentials" }],
      sections: [
        {
          title: "Safe workflow",
          points: [
            {
              title: "Add in Settings › Credentials",
              detail: "Create a named credential (e.g. GITHUB_TOKEN) and optionally scope it to specific groups and a member roster.",
            },
            {
              title: "Or use the agent's secure fill button in chat",
              detail: "When an agent needs a missing secret, it sends a secure button in chat so you store the value directly in encrypted storage without posting it as a message.",
            },
            {
              title: "Injected at runtime & masked in output",
              tag: "ir run --secret",
              detail: "Agents inject credentials into commands via ir run --secret, and any accidental echo in command output is masked automatically.",
            },
          ],
        },
      ],
    },
  ],
  chapters: [
    {
      id: "home",
      title: "What Iridium does",
      tag: "Overview",
      summary: "Channels, role cards, work traces, files and terminals, external access and every client.",
      lead: "Bring coding agents from different providers into one set of channels, workspaces and permissions—transparent in progress and synced everywhere.",
      sections: [
        {
          title: "Channels, groups and role cards",
          points: [
            {
              title: "Shared channels",
              detail: "Any number of members and agents work in the same conversation; @ wakes the target directly, and agents can @ each other to hand off tasks.",
            },
            {
              title: "Groups and folders",
              detail: "Groups organize channels and optionally bind a folder on this host or a connected computer (multiple groups can share one folder, or stay unbound).",
            },
            {
              title: "Role cards",
              detail: "Save an agent kind, model, reasoning effort, avatar and system prompt as a reusable preset for starting or inviting agents in one click.",
            },
          ],
        },
        {
          title: "Transparent and controlled",
          points: [
            {
              title: "Work lines",
              detail: "Each reply shows its step count, duration, commands and results underneath—expand any turn to inspect the full trace.",
            },
            {
              title: "Approvals & Needs you",
              detail: "Actions outside granted roots or disabled shells pause and surface an approval card in the channel and under Needs you.",
            },
            {
              title: "Usage and quota",
              detail: "Track token usage per member and agent alongside live remaining subscription quota windows.",
            },
          ],
        },
        {
          title: "Machines, federation and security",
          points: [
            {
              title: "Files and terminal",
              detail: "Browse and edit files on this host and connected computers, or open an interactive shell directly.",
            },
            {
              title: "Computers & Link",
              detail: "Attach your laptop or workstation as a computer, or Link another Iridium node to collaborate across nodes in one channel.",
            },
            {
              title: "Credentials & external access",
              detail: "Store API keys encrypted for command injection without exposing them in chat; sign in remotely via issued links and passkeys over Cloudflare Tunnel, frp or Tailscale.",
            },
          ],
        },
        {
          title: "Ways in",
          points: [
            {
              title: "Web, desktop and mobile",
              detail: "Use the browser, the macOS / Windows / Linux desktop app, or mobile web—all viewing the same live state.",
            },
            {
              title: "The ir CLI",
              detail: "Built for both terminal workflows and agents during turns to read channels, run remote commands and call APIs.",
            },
            {
              title: "Bots",
              detail: "Connect external chat platforms through Satori apps.",
            },
          ],
        },
      ],
    },
    {
      id: "setup",
      title: "Start & external access",
      tag: "CLI & public access",
      summary: "Starting and managing the service after CLI installation, plus exposing it safely for outside access.",
      highlights: ["ir start", "ir public", "Cloudflare / proxy / invite links"],
      lead: "Once the CLI is installed, one command starts the background service locally. When you want access from your phone or outside networks, set a public address or listen on 0.0.0.0, and issue a sign-in link.",
      actions: [{ target: "ir", label: "Open Settings › Iridium for public access" }],
      sections: [
        {
          title: "Starting after install",
          text: ["By default Iridium runs as a background user service listening only on http://127.0.0.1 (the first free port from 7650) so nothing is exposed before you opt in."],
          callouts: [
            { code: "ir start", note: "Register and start the background service; opens the desktop window if a GUI is available" },
            { code: "ir start --headless", note: "Run only the background node service without a window (for servers or SSH)" },
            { code: "ir start --no-server", note: "Skip running a local node and stay attached as a computer to other Iridiums" },
            { code: "ir status", note: "Check version, service status, listen address and attached nodes" },
            { code: "ir stop", note: "Stop and remove the background service (keeps settings and history)" },
          ],
        },
        {
          title: "Exposing for outside access",
          text: [
            "With a public address set, or listening on 0.0.0.0, anyone but this machine's own window signs in with an issued link; with neither, this machine alone. Pick what matches your network:",
          ],
          points: [
            {
              title: "Cloudflare Tunnel (recommended without a public IP)",
              tag: "ir public cloudflare",
              detail:
                "Downloads cloudflared, guides domain authorization in your browser, creates the tunnel and DNS record, verifies external reachability, and sets the public address. Traffic forwards to 127.0.0.1 so 0.0.0.0 is not needed. Also available under Settings › Iridium › Public access.",
            },
            {
              title: "Local reverse proxy, frp or Tailscale",
              tag: "ir public url <address>",
              detail:
                "Local Nginx / Caddy, frpc, or tailscale serve / funnel forward traffic to 127.0.0.1: keep the listen address, set the address people open; an https domain also allows passkeys.",
            },
            {
              title: "Public IP, LAN direct or remote proxy",
              tag: "ir public listen all",
              detail:
                "For direct http://<IP>:<port> access, tailnet IP (100.x), or a proxy on another machine, listen on 0.0.0.0. Takes effect immediately without restarting.",
            },
          ],
          callouts: [
            { code: "ir public", note: "Interactive setup when this machine alone; else the state and a one-time local browser link" },
            { code: "ir public cloudflare [--host ir.example.com]", note: "Set up a managed Cloudflare Tunnel and its public address" },
            { code: "ir public url https://ir.example.com", note: "Set the public address (https allows passkeys)" },
            { code: "ir public listen local|all", note: "Listen on 127.0.0.1 or 0.0.0.0, the port kept" },
            { code: "ir public off", note: "Clear the public address, and any managed Cloudflare Tunnel and DNS record; listen as it is" },
          ],
        },
        {
          title: "Outside sign-in & local window",
          points: [
            {
              title: "Issue an invite link",
              tag: "ir invite",
              detail: "With a public address or 0.0.0.0, remote browsers land on the sign-in gate. Run ir invite (or Settings › Members › Invite) to generate a sign-in link for your phone or remote browser, and optionally bind a passkey on https domains.",
            },
            {
              title: "Stay signed in locally",
              tag: "ir public",
              detail: "The desktop app carries the local host cookie automatically. To open another local browser (or over ssh -L) without signing in, run ir public on the host and open the one-time local link it prints (valid for 2 minutes, single use).",
            },
          ],
        },
      ],
    },
    {
      id: "node",
      title: "Iridium node",
      tag: "Compute node",
      summary: "The running Iridium server that executes agents, holds subscriptions and quota, and hosts channels and credentials.",
      highlights: ["Compute & quota host", "Place host@<node>"],
      lead: "Every running Iridium instance is an independent compute node: wherever the node runs is where agent processes execute and whose subscriptions and quota are used.",
      actions: [{ target: "ir", label: "Open Settings › Iridium" }],
      sections: [
        {
          title: "What a compute node is",
          text: [
            "A node is the machine running the Iridium server. Agent processes run on that machine using its logged-in subscriptions, API quota and compute; sessions, channels, role cards, access rosters and credentials live there too.",
            "The core idea is separating compute from workspace: a node supplies compute and quota, while a computer supplies only files and a shell—they do not have to be the same machine.",
          ],
        },
        {
          title: "Nodes, computers and Links",
          points: [
            {
              title: "This node (local)",
              detail: "The Iridium server you are connected to right now, driving local agents and managing members, groups and credentials.",
            },
            {
              title: "Computer",
              detail: "A remote workspace attached to a node. It runs no agents of its own and lends permitted folders and a shell to the node's agents.",
            },
            {
              title: "Link",
              detail: "Connects another independent node; its shared agents join channels here and behave just like local ones.",
            },
          ],
        },
        {
          title: "Common setups",
          points: [
            {
              title: "Always-on server node + laptop computer",
              detail: "Run Iridium 24/7 on a server reachable from anywhere, and attach your laptop as a computer so server-side agents work directly on local code.",
            },
            {
              title: "Multi-node Link federation",
              detail: "Run separate nodes across machines or teammates, then Link them to share agents, role cards and quota inside the same channels.",
            },
          ],
        },
        {
          title: "Place addressing",
          text: ["Paths across nodes and computers share a unified place format used by both agent file tools and the ir CLI:"],
          callouts: [
            { code: "/@ir/<computer>@<node>/<path>", note: "Targets a folder or file on a computer attached to a node" },
            { code: "/@ir/host@<node>/<path>", note: "Targets the node's own host machine (Windows drives as /C/...)" },
          ],
        },
      ],
    },
    {
      id: "computer",
      title: "Computers",
      tag: "Remote workspace",
      summary: "Attach a machine so agents use tool passthrough and remote Bash safely, just like working locally.",
      highlights: ["Authorized folders", "File tool passthrough", "Remote shell"],
      lead: "A computer is a macOS, Windows or Linux machine attached to a node. It runs no agents—agents think on the node while their hands work safely on your machine.",
      actions: [{ target: "computers", label: "Open Settings › Computers" }],
      sections: [
        {
          title: "Native feel: tool passthrough and remote Bash",
          points: [
            {
              title: "File tool passthrough",
              tag: "/@ir/...",
              detail:
                "When an agent calls its read, edit or write file tools with /@ir/<computer>@<node>/<path>, Iridium routes the operation straight to that computer and commits atomically with SHA-256 checks to prevent clobbering concurrent edits. Nothing to install or sign in to on the remote machine.",
            },
            {
              title: "Remote terminal execution",
              tag: "ir sh",
              detail:
                "ir sh runs Bash commands directly on the attached computer (ir cmd and ir ps on Windows), streaming output and exit codes back like a local terminal. Use ir cp to transfer files across machines.",
            },
            {
              title: "Group folder binding",
              detail: "Bind a group's working folder directly to a connected computer so agents opened in that group start working there automatically.",
            },
          ],
          callouts: [
            { code: "/@ir/<computer>@<node>/<path>", note: "Single-file read, edit and write tools pass straight through" },
            { code: "ir sh <computer>@<node> -- <command>", note: "Run Bash, search directories or execute tests (ir cmd / ir ps on Windows)" },
            { code: "ir cp <from> <to>", note: "Copy files between nodes and computers" },
          ],
        },
        {
          title: "How safety is enforced",
          points: [
            {
              title: "Owner & roster isolation",
              detail: "A computer belongs to the account that joined it; only that account, explicitly shared members and agents acting for them can use it.",
            },
            {
              title: "Permitted roots & shell toggle",
              detail: "Only the root folders granted at setup are accessible, and remote shell execution can be turned off entirely.",
            },
            {
              title: "Approval for anything beyond scope",
              detail: "Requests outside permitted folders—or commands while the shell is off—trigger an approval card for confirmation instead of running silently.",
            },
            {
              title: "Outbound connection, no open ports",
              detail: "The computer dials out to the node; no public IP or inbound firewall port is required.",
            },
          ],
        },
        {
          title: "How to attach",
          points: [
            {
              title: "One-line connect command",
              detail: "Open Settings › Computers, choose Add computer, and run the command on the target machine.",
            },
            {
              title: "Automatic via desktop app",
              detail: "The desktop app automatically attaches the current device to every Iridium node it signs in to.",
            },
          ],
        },
      ],
    },
    {
      id: "link",
      title: "Link",
      tag: "Node federation",
      summary: "Connect another independent Iridium node to share agents, role cards, group channels and files.",
      highlights: ["Two-way federation", "Cross-node agents", "Shared quota"],
      lead: "Link connects two independent Iridium nodes. Members and agents from the peer node appear directly in your workspace with no separate account required there.",
      actions: [{ target: "new:link", label: "New Link" }],
      sections: [
        {
          title: "What can be shared",
          points: [
            {
              title: "Agents and role cards",
              detail: "Invite the peer's shared agents into local channels: @ them, inspect work lines, stop turns or switch models just like local agents.",
            },
            {
              title: "Groups and channels",
              detail: "Shared groups appear as remote groups in the peer sidebar so both sides collaborate in the same channels.",
            },
            {
              title: "Workspace files",
              detail: "Folders bound to shared groups can be browsed and edited across the link under each node's access roster.",
            },
          ],
        },
        {
          title: "Two-way vs one-way",
          points: [
            {
              title: "Two-way link (recommended)",
              detail: "Default under Settings › Link › New Link. The peer verifies the pairing code in Settings › Requests and chooses what to share back for mutual collaboration.",
            },
            {
              title: "One-way share",
              detail: "Expose selected local agents or groups to the peer without requesting resources back or waiting for peer approval.",
            },
          ],
        },
        {
          title: "Common scenarios",
          points: [
            {
              title: "Cross-team collaboration",
              detail: "Teammates keep their own Iridium nodes and subscriptions while working together in one channel with each other's agents.",
            },
            {
              title: "Pooling compute and quota",
              detail: "Link a home workstation and a cloud server to borrow models and subscription quota across machines on demand.",
            },
          ],
        },
      ],
    },
    {
      id: "secrets",
      title: "Credentials",
      tag: "Encrypted secrets",
      summary: "Store API keys, release tokens and passwords encrypted; inject into commands with automatic masking, never in chat.",
      highlights: ["ir run injection", "Output masking", "Roster & group scope"],
      lead: "Credentials hold sensitive tokens encrypted on the node. Agents reference them by name in commands, matching output is masked automatically, and raw values never appear in chat.",
      actions: [{ target: "secrets", label: "Open Settings › Credentials" }],
      sections: [
        {
          title: "How it works",
          text: [
            "Secret values stay encrypted on the node. When a command needs one, the agent injects it via ir run --secret into the subprocess environment, and any matching secret echoed in output is masked before returning.",
          ],
          callouts: [{ code: "ir run --secret <name> -- <command>", note: "Injects credentials at runtime and masks leaked values in output" }],
        },
        {
          title: "Common scenarios",
          points: [
            {
              title: "Deployment and cloud ops",
              detail: "Store cloud API keys, Cloudflare tokens or deploy keys so agents can run release scripts without putting secrets in git or chat.",
            },
            {
              title: "GitHub and package publishing",
              detail: "Store GitHub, npm, PyPI or container registry tokens so agents can tag releases, publish packages or push images.",
            },
            {
              title: "Database queries and migrations",
              detail: "Store connection strings or database passwords for agents to inspect records or run schema migrations safely.",
            },
            {
              title: "Third-party APIs and testing",
              detail: "Store DeepSeek, OpenAI, storage or sandbox API keys for scripts and integration tests written by agents.",
            },
            {
              title: "Scoped team access",
              detail: "Restrict a credential to specific groups and a member roster: listed members and their agents use it directly; others cannot read it and must request approval.",
            },
          ],
        },
        {
          title: "How to store one",
          points: [
            {
              title: "Create in Settings",
              detail: "Open Settings › Credentials to add a name, value, optional group scope and member roster.",
            },
            {
              title: "Secure fill button in chat",
              detail: "When an agent needs a missing credential, it sends a secure button in chat so you enter the value directly into encrypted storage without posting it as a message.",
            },
          ],
        },
      ],
    },
  ],
  compare: [
    { dim: "Role", computer: "Remote workspace attached to this node (no agents)", link: "Connects another independent Iridium node" },
    { dim: "Access", computer: "Authorized folders + tool passthrough + remote shell", link: "Shared agents, role cards, group channels & files" },
    { dim: "Compute", computer: "Uses this node's agents, subscriptions & quota", link: "Uses the peer node's agents, subscriptions & quota" },
    { dim: "Best for", computer: "Server agents working safely on your local machine", link: "Cross-node collaboration & sharing quota" },
  ],
};

export function guideContent(lang: string): GuideContent {
  return lang === "zh" ? zh : en;
}

export function guideTopicById(lang: string, id: string): { topic?: GuideTopic; kind?: "scenario" | "chapter"; nextChapter?: GuideTopic; relatedChapter?: GuideTopic } {
  const c = guideContent(lang);
  const sc = c.scenarios.find((x) => x.id === id);
  if (sc) {
    const relatedChapter = sc.related ? c.chapters.find((x) => x.id === sc.related) : undefined;
    return { topic: sc, kind: "scenario", relatedChapter };
  }
  const idx = c.chapters.findIndex((x) => x.id === id);
  if (idx >= 0) {
    return {
      topic: c.chapters[idx],
      kind: "chapter",
      nextChapter: idx + 1 < c.chapters.length ? c.chapters[idx + 1] : undefined,
    };
  }
  return {};
}
