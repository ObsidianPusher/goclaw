import { describe, expect, it } from "vitest";
import { normalizeMarkdownForDisplay, sanitizeDisplayContent, stripAssistantProcessLeakage } from "./chat-content";

describe("stripAssistantProcessLeakage", () => {
  it("strips think blocks and tool transcripts before the final answer", () => {
    const raw = `思考中

web_search
炮裙 是什么意思
完成

web_search
炮裙 AV 术语
完成
<think>搜索结果没有直接回答。</think>
11:56
复制

“炮裙”常见是服饰词，不是稳定 AV 术语。`;

    expect(stripAssistantProcessLeakage(raw)).toBe("“炮裙”常见是服饰词，不是稳定 AV 术语。");
  });

  it("keeps normal assistant content unchanged", () => {
    const raw = "这是正常回答。\n\n第二段也应保留。";
    expect(stripAssistantProcessLeakage(raw)).toBe(raw);
  });
});

describe("sanitizeDisplayContent", () => {
  it("removes attachment placeholder header when gallery already renders it", () => {
    const raw = "[image.png]\n\n这里是正文";
    expect(sanitizeDisplayContent(raw, "assistant", ["image.png"])).toBe("这里是正文");
  });
});

describe("normalizeMarkdownForDisplay", () => {
  it("repairs collapsed headings and markdown tables", () => {
    const raw = "##概率评估|情景 |发生概率 |依据 |\n|------|---------|------|\n|永远回不到 $4,939 |<5% |极端情况 |";

    expect(normalizeMarkdownForDisplay(raw)).toBe(
      "## 概率评估\n\n|情景 |发生概率 |依据 |\n|------|---------|------|\n|永远回不到 $4,939 |<5% |极端情况 |",
    );
  });

  it("splits inline subheadings while preserving fenced code blocks", () => {
    const raw = "##场景总览###1.长期高利率###2.美元走强\n\n```md\n##不要动###1\n|a|b|\n```";

    expect(normalizeMarkdownForDisplay(raw)).toBe(
      "## 场景总览\n\n### 1.长期高利率\n\n### 2.美元走强\n\n```md\n##不要动###1\n|a|b|\n```",
    );
  });
});
