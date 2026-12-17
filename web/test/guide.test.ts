import { describe, expect, it } from "vitest";
import { guideContent, guideTopicById } from "../src/guidetopics";

describe("guidetopics", () => {
  it("keeps zh and en scenario/chapter structures aligned", () => {
    const zh = guideContent("zh");
    const en = guideContent("en");

    expect(zh.scenarios.map((s) => s.id)).toEqual(en.scenarios.map((s) => s.id));
    expect(zh.chapters.map((c) => c.id)).toEqual(en.chapters.map((c) => c.id));
    expect(zh.compare.length).toBe(en.compare.length);

    for (let i = 0; i < zh.scenarios.length; i++) {
      expect(zh.scenarios[i].related).toEqual(en.scenarios[i].related);
      expect(zh.scenarios[i].actions?.map((a) => a.target)).toEqual(en.scenarios[i].actions?.map((a) => a.target));
    }
    for (let i = 0; i < zh.chapters.length; i++) {
      expect(zh.chapters[i].actions?.map((a) => a.target)).toEqual(en.chapters[i].actions?.map((a) => a.target));
    }
  });

  it("resolves every scenario's related chapter and chapter progression", () => {
    for (const lang of ["zh", "en"] as const) {
      const content = guideContent(lang);
      for (const sc of content.scenarios) {
        const res = guideTopicById(lang, sc.id);
        expect(res.topic?.id).toBe(sc.id);
        expect(res.kind).toBe("scenario");
        expect(res.nextChapter).toBeUndefined();
        if (sc.related) expect(res.relatedChapter?.id).toBe(sc.related);
      }
      for (let i = 0; i < content.chapters.length; i++) {
        const ch = content.chapters[i];
        const res = guideTopicById(lang, ch.id);
        expect(res.topic?.id).toBe(ch.id);
        expect(res.kind).toBe("chapter");
        expect(res.index).toBe(i);
        if (i + 1 < content.chapters.length) expect(res.nextChapter?.id).toBe(content.chapters[i + 1].id);
        else expect(res.nextChapter).toBeUndefined();
      }
    }
  });
});
