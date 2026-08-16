import type { HttpClient } from "./http-client";
import type { Message, SessionInfo, SessionPreview, SessionUsage } from "@/types/session";
import type { RunActivity } from "@/types/chat";

export async function listChatSessions(http: HttpClient, agentId: string): Promise<SessionInfo[]> {
  const res = await http.get<{ sessions?: SessionInfo[] }>("/v1/sessions", agentId ? { agentId } : undefined);
  return res.sessions ?? [];
}

async function getSessionPreview(
  http: HttpClient,
  sessionKey: string,
): Promise<SessionPreview> {
  return http.get<SessionPreview>(`/v1/sessions/${encodeURIComponent(sessionKey)}`);
}

export async function getChatSessionMessages(
  http: HttpClient,
  sessionKey: string,
): Promise<Message[]> {
  const res = await getSessionPreview(http, sessionKey);
  return res.messages ?? [];
}

export interface ChatSessionStatus {
  isRunning?: boolean;
  runId?: string;
  activity?: RunActivity | null;
  usage?: SessionUsage | null;
}

export async function getChatSessionStatus(
  http: HttpClient,
  sessionKey: string,
): Promise<ChatSessionStatus> {
  const res = await getSessionPreview(http, sessionKey);
  return {
    isRunning: false,
    activity: null,
    usage: res.usage ?? null,
  };
}

export async function deleteChatSession(http: HttpClient, sessionKey: string): Promise<void> {
  await http.delete<void>(`/v1/sessions/${encodeURIComponent(sessionKey)}`);
}
