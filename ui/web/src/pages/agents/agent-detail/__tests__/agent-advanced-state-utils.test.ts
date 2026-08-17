import { describe, expect, it } from "vitest";
import { buildAdvancedUpdatePayload } from "../agent-advanced-state-utils";
import type { AgentData } from "@/types/agent";

function makeAgent(): AgentData {
  return {
    id: "agent-1",
    agent_key: "agent-1",
    owner_id: "owner",
    provider: "openai",
    model: "gpt-5.6-luna",
    context_window: 40000,
    max_tool_iterations: 30,
    workspace: "/tmp/agent-1",
    restrict_to_workspace: true,
    agent_type: "predefined",
    is_default: false,
    status: "active",
  };
}

describe("buildAdvancedUpdatePayload", () => {
  it("builds update payload with reasoning config", () => {
    const updates = buildAdvancedUpdatePayload({
      agent: makeAgent(),
      currentProvider: undefined,
      providersLoading: false,
      providerModelsLoading: false,
      expertReasoningAvailable: false,
      reasoningMode: "inherit",
      reasoningEffort: "off",
      reasoningExpert: false,
      reasoningFallback: "downgrade",
      thinkingLevel: "off",
      chatgptRouting: {},
      wsSharing: {},
    });

    expect(updates.reasoning_config).toEqual({ override_mode: "inherit" });
  });
});
