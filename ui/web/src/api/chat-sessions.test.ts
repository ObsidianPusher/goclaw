import { afterEach, describe, expect, it, vi } from "vitest";

import { HttpClient } from "./http-client";
import {
  deleteChatSession,
  getChatSessionMessages,
  getChatSessionStatus,
  listChatSessions,
} from "./chat-sessions";

function createHttpClient() {
  return new HttpClient("https://example.com", () => "token-123", () => "user-42");
}

function installLocalStorageStub() {
  const store = new Map<string, string>();
  vi.stubGlobal("localStorage", {
    getItem: (key: string) => store.get(key) ?? null,
    setItem: (key: string, value: string) => void store.set(key, value),
    removeItem: (key: string) => void store.delete(key),
    clear: () => void store.clear(),
  });
}

describe("chat session HTTP adapter", () => {
  afterEach(() => {
    vi.restoreAllMocks();
    vi.unstubAllGlobals();
  });

  it("lists chat sessions through /v1/sessions with agentId query", async () => {
    installLocalStorageStub();
    const payload = {
      sessions: [
        { key: "agent:zhihui:sse:direct:conv-1", messageCount: 2, created: "2026-08-16T00:00:00Z", updated: "2026-08-16T00:01:00Z" },
      ],
    };
    const fetchMock = vi.fn()
      .mockResolvedValueOnce(
        new Response(JSON.stringify(payload), {
          status: 200,
          headers: { "content-type": "application/json" },
        }),
      )
      .mockResolvedValueOnce(
        new Response(JSON.stringify(payload), {
          status: 200,
          headers: { "content-type": "application/json" },
        }),
      );
    vi.stubGlobal("fetch", fetchMock as unknown as typeof fetch);

    const result = await listChatSessions(createHttpClient(), "zhihui");

    expect(result).toEqual(payload.sessions);
    expect(fetchMock).toHaveBeenCalledWith(
      "https://example.com/v1/sessions?agentId=zhihui",
      expect.objectContaining({ method: "GET" }),
    );
  });

  it("loads chat history and usage through /v1/sessions/{key}", async () => {
    installLocalStorageStub();
    const sessionKey = "agent:zhihui:sse:direct:conv/1";
    const payload = {
      key: sessionKey,
      messages: [{ role: "user", content: "hi" }],
      usage: { estimatedTokens: 128, contextWindow: 40000 },
    };
    const fetchMock = vi.fn()
      .mockResolvedValueOnce(
        new Response(JSON.stringify(payload), {
          status: 200,
          headers: { "content-type": "application/json" },
        }),
      )
      .mockResolvedValueOnce(
        new Response(JSON.stringify(payload), {
          status: 200,
          headers: { "content-type": "application/json" },
        }),
      );
    vi.stubGlobal("fetch", fetchMock as unknown as typeof fetch);

    const messages = await getChatSessionMessages(createHttpClient(), sessionKey);
    const status = await getChatSessionStatus(createHttpClient(), sessionKey);

    expect(messages).toEqual(payload.messages);
    expect(status).toEqual({
      isRunning: false,
      usage: payload.usage,
      activity: null,
    });
    expect(fetchMock).toHaveBeenNthCalledWith(
      1,
      "https://example.com/v1/sessions/agent%3Azhihui%3Asse%3Adirect%3Aconv%2F1",
      expect.objectContaining({ method: "GET" }),
    );
    expect(fetchMock).toHaveBeenNthCalledWith(
      2,
      "https://example.com/v1/sessions/agent%3Azhihui%3Asse%3Adirect%3Aconv%2F1",
      expect.objectContaining({ method: "GET" }),
    );
  });

  it("deletes chat sessions through /v1/sessions/{key}", async () => {
    installLocalStorageStub();
    const fetchMock = vi.fn().mockResolvedValue(
      new Response(JSON.stringify({ ok: true }), {
        status: 200,
        headers: { "content-type": "application/json" },
      }),
    );
    vi.stubGlobal("fetch", fetchMock as unknown as typeof fetch);

    await deleteChatSession(createHttpClient(), "agent:zhihui:sse:direct:conv-2");

    expect(fetchMock).toHaveBeenCalledWith(
      "https://example.com/v1/sessions/agent%3Azhihui%3Asse%3Adirect%3Aconv-2",
      expect.objectContaining({ method: "DELETE" }),
    );
  });
});
