import { describe, expect, it } from "vitest";
import { deriveChannelGeneralState } from "./channel-general-tab";
import type { ChannelInstanceData } from "@/types/channel";

const instance = (overrides: Partial<ChannelInstanceData> = {}): ChannelInstanceData => ({
  id: "channel-1",
  name: "telegram",
  display_name: "Old name",
  channel_type: "telegram",
  agent_id: "agent-1",
  config: { dm_policy: "pairing", require_mention: true },
  enabled: true,
  is_default: false,
  has_credentials: true,
  created_by: "owner",
  created_at: "",
  updated_at: "",
  ...overrides,
});

describe("deriveChannelGeneralState", () => {
  it("rebuilds local state from refreshed instance data", () => {
    expect(deriveChannelGeneralState(instance({
      display_name: "New name",
      agent_id: "agent-2",
      enabled: false,
      config: { dm_policy: "allow", require_mention: false },
    }))).toEqual({
      displayName: "New name",
      agentId: "agent-2",
      enabled: false,
      policyValues: { dm_policy: "allow", require_mention: false },
    });
  });
});
