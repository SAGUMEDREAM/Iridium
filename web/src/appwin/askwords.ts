// The words of a session's ask's card (chat/askcard.tsx) in the app's own pages: the page's own
// (i18n zh.ts, en.ts) written again in the app's table (words.ts), so the app's bundle does not
// carry the page's dictionaries (test/appaskwords.test.ts keeps them the same).
import type { AskSay } from "../chat/askcard";
import { w } from "./words";

type AskKey = Parameters<AskSay>[0];

export const ASK_ZH = {
  "ask.runCommand": "运行命令",
  "ask.edit": "改文件",
  "ask.read": "读文件",
  "ask.web": "访问网页",
  "ask.useTool": "用工具",
  "ask.plan": "确认计划",
  "ask.question": "提问",
  "ask.allow": "允许",
  "ask.deny": "拒绝",
  "ask.always": "本会话一直允许",
  "ask.approve": "照此执行",
  "ask.keepPlanning": "继续修改",
  "ask.cwd": "目录",
  "ask.why": "说明",
  "ask.input": "参数",
  "ask.reason": "理由（可不写）",
  "ask.own": "其他回答",
  "ask.multi": "可多选",
  "ask.send": "回答",
  "ask.escalated": "{name} 已转交",
  "ask.escalatedWhy": "{name} 已转交：{reason}",
} satisfies Partial<Record<AskKey, string>>;

export const askSay: AskSay = (key, vars) => w((ASK_ZH as Partial<Record<AskKey, string>>)[key] ?? key, vars);
