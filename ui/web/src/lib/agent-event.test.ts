import { describe, expect, it } from "vitest";
import { isAgentEventForSession } from "./agent-event";
import type { AgentEventPayload } from "@/types/chat";

describe("isAgentEventForSession", () => {
  const baseEvent: AgentEventPayload = {
    type: "tool.call",
    agentId: "agent-1",
    runId: "run-1",
  };

  it("accepts events without sessionKey", () => {
    expect(isAgentEventForSession(baseEvent, "session-a")).toBe(true);
  });

  it("accepts matching current sessionKey", () => {
    expect(isAgentEventForSession({ ...baseEvent, sessionKey: "session-a" }, "session-a")).toBe(true);
  });

  it("accepts matching expected sessionKey during optimistic send", () => {
    expect(isAgentEventForSession({ ...baseEvent, sessionKey: "session-b" }, "session-a", "session-b")).toBe(true);
  });

  it("rejects unrelated sessionKey", () => {
    expect(isAgentEventForSession({ ...baseEvent, sessionKey: "session-b" }, "session-a")).toBe(false);
  });
});
