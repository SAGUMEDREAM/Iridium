# 判权引擎（设计，2026-12-19）

`docs/access.md` 定的是规则（谁有什么权限）。这里定的是代码怎么走：一次请求代表谁、在哪里判、长时间的操作怎么撤。全部放在 `internal/server/may.go`，别处不再自己判。

起因：#1193 那批修的 5 处都是同一类问题，每处各自拿一份名单、各自写一遍规则（kumo #1200：一条线贯穿，以后加新链路照规范写）。

## 现状里的三处分叉

| 分叉 | 现在的代码 | 后果 |
|---|---|---|
| 这次请求带着谁的权限 | `turnMay`（本机回合）、`linkTurnHolders`（请求头）、`checkMachine` 里的旧版分支（只有 `For`）、`term.LinkCommand.Holders`（终端里存的快照） | 快照不跟着变。回合里本人自撤（`revokeTurnPerm`）不触发任何复查，远端终端和里面的嵌套 `ir` 一直带旧名单（Genta #1199） |
| 进门的规则和撤权的规则 | 进门：`checkMachine`。撤权：`revoke.go` 的 `affected()`，80 行，另写了一遍规则 | 两边对不上就漏。#1193 的两个漏网（Bob 的终端、未绑定设备的 socket）都出在 `affected()` |
| 判权函数 | `s.can(` 32 处、`linkRights(` 19 处、`nonGuest(` 50 处、`usesWhole(` 23 处，有的看持有人并集，有的只看单个身份 | 同一个人在两条路上结果不同 |

## 引擎：四个函数

```go
// holders：c 这次请求带着谁的权限（现在的，不是请求开始时的），以及是否全部撤光。
func (s *Server) holders(c caller) (hs []caller, revoked bool)

// rights：一个持有人在 at 上有什么。全仓库只有这里调 can 和 linkGrant。
func (s *Server) rights(h caller, at string) (store.Access, *access.Denied)

// may：持有人里有一个满足 need 就过。返回 nil，或第一位持有人的拒绝。
func (s *Server) may(c caller, at string, need access.Need) error

// admit：现在判一次 may；之后每次变更再判，判不过就调 stop。release 是操作自己结束时调的。
func (s *Server) admit(c caller, at string, need access.Need, stop func()) (release func(), err error)

// recheckLeases：把 admit 登记过的全部重判一遍。任何变更都只调它。
func (s *Server) recheckLeases()
```

- `at` 沿用名单的键：`host`、电脑 ID、`link:<ID>`、`secret:<NAME>`。
- `need` 沿用 `access.Need`：`NeedBash`（用）、`NeedAdmin`（管名单）、`NeedUser`（全部群组）。
- 例：`s.may(c, store.Host, access.NeedBash)` 就是今天的 `checkMachine(c, "host")`。

### holders 的四个来源

| 调用者 | 名单 |
|---|---|
| Link 终端里的嵌套 `ir`（`c.linkCommand`） | 远端回合表里 `(App, Agent)` 那一项 |
| Link 来的 Agent（登录是 `agent:<会话>`） | 请求头 `Iridium-Link-Holders`，同时写进远端回合表；没有这个头（旧版节点）就是 `[For]` |
| 本机回合里的 Agent（`c.session`） | `liveTurnHolders(会话)` |
| 其余（人、Bot、脚本、电脑 TOKEN、本机入口） | `[c]` |

**远端回合表**：`map[{app, agent string}][]string`，在内存里。两处写入：这个 Agent 每次带头来的请求；发起节点在名单变化时推来的 `POST internal/link/holders {agent, holders}`（发起节点在 `linkLogin` 里记下这个会话把名单发给过哪些节点，变化时推给它们；对面是旧版回 404 就忽略）。表里的名单一变就调 `recheck()`。

这样终端和 socket 不再存名单快照：它们存的是调用者，名单每次现取。`term.LinkCommand` 的 `Holders`、`HoldersSet` 只留作重启后恢复表用。

`For`、`originOf` 只记这一轮是谁的（归属、用量、显示），不进 `holders`，不参与判权。

### admit 为什么把"判"和"登记"合成一次调用

登记时不传规则，传的是和进门同样的三个参数。撤权时重跑的就是进门那一次 `may`，没有第二份规则可写，`affected()` 可以整段删掉。`recheck()` 不带"谁变了"的参数：全部重判，没受影响的照样通过（登记的操作是几十个的量级）。

调 `recheck()` 的地方：名单改动、Link 开关、登录删除（现在调 `enforce` 的 6 处）、回合持有人加入或撤销（`revokeTurnPerm`、`revokePeerTurn`、`refreshTurnHolders`，现在不调）、远端回合表变化。

文件流这类自己轮询的（`folder.Checked`、`CheckStream`），回调里直接调 `may`，不用登记。

## 规范（以后加新链路照这个写）

1. 判权只调 `may`。`may.go` 之外不出现 `s.can(`、`linkGrant(`、`liveTurnHolders(`、`.linkHolders`、`checkMachineOne(`。
2. 不自己拼名单，只调 `holders`。
3. 开着不关的东西（终端、socket、回调、远端桌面、Bot 的活）用 `admit` 进门，不用 `may`。
4. 对面告诉本机的名单缓存（`receivedGrant`、`mayDirectPeer`、`receivedNodeAdmin`）只用来显示和写提示词，不拦操作；真正的判断在对面。

**守住规范的测试**（`may_scan_test.go`，扫 `internal/server/*.go`）：
- 第 1、2 条里的每个名字，在 `may.go` 之外的出现次数记在测试里，只许减：多了失败，少了也失败（要求把数字改小）。迁移一处减一处，减到 0 为止。
- `websocket.Accept(`、`.Hijack()` 所在的函数里必须有 `s.admit(`，例外逐条写明原因（现有 4 处，Link 节点之间自己的连接是例外）。
- `receivedGrant(` 只许出现在列出的显示文件里。

## 步骤

每步一个提交，`go test ./...`、`go vet ./...` 通过，`access_table_test` 的表一行不改（行为不变）。

0. 先把 #1193 那批提交（Genta #1199 已复核）。
1. **`may.go`：`holders`、`rights`、`may`。** `checkMachineOne` 改成 `rights`；`turnMay`、`turnCandidates`、`selectHolder`、`linkTurnHolders` 和 `checkMachine` 里的请求头分支并进 `holders`；`checkMachine`、`usesWhole` 留名字，函数体只剩一行 `may`，搬进 `may.go`；`effectiveTurnHolder`、`turnHolderActive`、`linkLogin` 改调 `holders`。加扫描测试，记下当时的数字。
2. **`admit`、`recheck`、远端回合表。** 终端（`terms.go`）、`termSocks`、`linkCallbacks`、Bot 的活（`enforceBotWork`）、远端桌面改用 `admit`；删掉 `enforce` 里对应的分支和 `termSocks` 类型；三处回合撤销调 `recheck()`；加 `internal/link/holders` 推送。新测试：开远端终端，发起人自撤，终端被停，嵌套 `ir` 回 403（Genta #1199 的用例）。
3. **其余判权迁进来（另议，不在这一批）。** `nonGuest`、`hasAll`、`manager`、`canAdmin`、`linkRights` 的各处；`enforce` 里剩下的回合、定时唤醒、脚本；频道。这一步有一件事要先定：`nonGuest` 这类只认本机名单，`may(c, "host", …)` 对 Link 来的人认的是 Link 名单，哪些接口对 Link 的 Member 开放要逐条对 `access_table_test` 定，不能整体替换。
