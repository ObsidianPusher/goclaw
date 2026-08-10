import { describe, expect, it } from "vitest";
import { DEFAULTS } from "./system-settings-constants";
import {
  buildSessionContextSystemConfigUpdates,
  percentToShareString,
  shareToPercentString,
} from "./system-settings-session-context-utils";

describe("system-settings-session-context-utils", () => {
  it("converts share values to percentage strings and back", () => {
    expect(shareToPercentString("0.85")).toBe("85");
    expect(shareToPercentString("0.3333")).toBe("33.33");
    expect(percentToShareString("85")).toBe("0.85");
    expect(percentToShareString("33.33")).toBe("0.3333");
  });

  it("persists pruning mode off when global pruning is disabled", () => {
    const init = {
      ...DEFAULTS.sessionContext,
      pruningEnabled: true,
      pruningTtl: "5m",
      pruningSoftTrimRatioPct: "30",
    };
    const current = {
      ...init,
      pruningEnabled: false,
      pruningSoftTrimRatioPct: "45",
    };

    expect(buildSessionContextSystemConfigUpdates(init, current)).toEqual({
      "agent.context_pruning.mode": "off",
      "agent.context_pruning.soft_trim_ratio": "0.45",
    });
  });
});
