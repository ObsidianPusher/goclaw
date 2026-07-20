import type { AgentEventPayload } from "@/types/chat";

/**
 * Returns true when an agent event belongs to the currently viewed session.
 *
 * Rules:
 * - If the event carries a sessionKey, it must match either the active session
 *   or a pending expected session during optimistic send flow.
 * - If the event has no sessionKey, accept it and let runId / agentId guards
 *   handle the rest. Some transport paths omit sessionKey on intermediate events.
 */
export function isAgentEventForSession(
  event: AgentEventPayload | null | undefined,
  activeSessionKey: string,
  expectedSessionKey?: string | null,
): boolean {
  if (!event) return false;
  if (!event.sessionKey) return true;
  return event.sessionKey === activeSessionKey || event.sessionKey === expectedSessionKey;
}
