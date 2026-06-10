import { describe, expect, it } from "vitest";
import { sanitizeDisplayContent, stripAssistantProcessLeakage } from "./chat-content";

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
