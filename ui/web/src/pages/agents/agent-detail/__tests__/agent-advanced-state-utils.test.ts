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
    context_pruning: { mode: "off" },
  };
}

describe("buildAdvancedUpdatePayload", () => {
  it("forces context_pruning.mode=cache-ttl when pruning is enabled from an off state", () => {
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
      comp: {},
      pruneEnabled: true,
      prune: { mode: "off", ttl: "5m" },
    });

    expect(updates.context_pruning).toEqual({ mode: "cache-ttl", ttl: "5m" });
  });
});
