import { Fragment } from "react";
import { describe, expect, it } from "vitest";
import { serializeClipboardText } from "./clipboard";

describe("serializeClipboardText", () => {
  it("keeps plain strings unchanged", () => {
    expect(serializeClipboardText("基础多 mainId 实现")).toBe("基础多 mainId 实现");
  });

  it("extracts readable text from mixed React nodes instead of [object Object]", () => {
    const value = [
      <span key="prefix">基础多 mainId 实现</span>,
      "：",
      <strong key="suffix">810 产线分支</strong>,
    ];

    expect(serializeClipboardText(value)).toBe("基础多 mainId 实现：810 产线分支");
  });

  it("preserves line breaks for block nodes", () => {
    const value = (
      <Fragment>
        <div>亚新科老线打印</div>
        <div>亚新科新线打印</div>
      </Fragment>
    );

    expect(serializeClipboardText(value)).toBe("亚新科老线打印\n亚新科新线打印");
  });

  it("prefers human-readable text fields on plain objects", () => {
    expect(serializeClipboardText({ label: "checkout 仅保存数据，不校验" })).toBe("checkout 仅保存数据，不校验");
  });

  it("falls back to JSON for objects without text fields", () => {
    expect(serializeClipboardText({ code: 500, retry: false })).toBe('{\n  "code": 500,\n  "retry": false\n}');
  });
});
