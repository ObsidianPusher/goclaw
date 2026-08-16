import { afterEach, describe, expect, it, vi } from "vitest";

import { streamChatCompletions } from "./chat-completions";
import { HttpClient } from "./http-client";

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

function createSseResponse(lines: string[]) {
  const encoder = new TextEncoder();
  let sent = false;
  const stream = new ReadableStream<Uint8Array>({
    start(controller) {
      if (sent) return;
      sent = true;
      controller.enqueue(encoder.encode(lines.join("\n\n") + "\n\n"));
      controller.close();
    },
  });

  return new Response(stream, {
    status: 200,
    headers: {
      "Content-Type": "text/event-stream",
    },
  });
}

function createChunkedSseResponse(chunks: Uint8Array[]) {
  let sent = false;
  const stream = new ReadableStream<Uint8Array>({
    start(controller) {
      if (sent) return;
      sent = true;
      for (const chunk of chunks) {
        controller.enqueue(chunk);
      }
      controller.close();
    },
  });

  return new Response(stream, {
    status: 200,
    headers: {
      "Content-Type": "text/event-stream; charset=utf-8",
    },
  });
}

describe("streamChatCompletions", () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("posts chat history to /v1/chat/completions and streams assistant deltas", async () => {
    installLocalStorageStub();
    const fetchMock = vi.fn(async (..._args: unknown[]) =>
      createSseResponse([
        'data: {"id":"chatcmpl-1","choices":[{"index":0,"delta":{"role":"assistant"},"finish_reason":null}]}',
        'data: {"id":"chatcmpl-1","choices":[{"index":0,"delta":{"content":"Hello"},"finish_reason":null}]}',
        'data: {"id":"chatcmpl-1","choices":[{"index":0,"delta":{"content":" world"},"finish_reason":"stop"}]}',
        "data: [DONE]",
      ]),
    );
    vi.stubGlobal("fetch", fetchMock);

    const chunks: string[] = [];
    const result = await streamChatCompletions(createHttpClient(), {
      agentId: "zhihui",
      sessionKey: "agent:zhihui:ws:direct:session-1",
      messages: [
        { role: "user", content: "Hi" },
        { role: "assistant", content: "Hello, how can I help?" },
        { role: "user", content: "Tell me a joke" },
      ],
      onChunk: (chunk) => chunks.push(chunk),
    });

    expect(fetchMock).toHaveBeenCalledTimes(1);
    const calls = fetchMock.mock.calls as Array<[string, RequestInit | undefined]>;
    const call = calls[0];
    expect(call).toBeDefined();
    const [url, init] = call!;
    expect(url).toBe("https://example.com/v1/chat/completions");
    expect(init).toMatchObject({
      method: "POST",
      headers: expect.objectContaining({
        Authorization: "Bearer token-123",
        "X-GoClaw-User-Id": "user-42",
        "Content-Type": "application/json",
      }),
    });
    expect(JSON.parse(String(init?.body))).toEqual({
      model: "agent:zhihui",
      stream: true,
      user: "user-42",
      session_key: "agent:zhihui:ws:direct:session-1",
      messages: [
        { role: "user", content: "Hi" },
        { role: "assistant", content: "Hello, how can I help?" },
        { role: "user", content: "Tell me a joke" },
      ],
    });
    expect(chunks).toEqual(["Hello", " world"]);
    expect(result).toEqual({
      content: "Hello world",
      finishReason: "stop",
    });
  });

  it("keeps Chinese content intact when UTF-8 bytes are split across stream chunks", async () => {
    installLocalStorageStub();
    const encoder = new TextEncoder();
    const payload = 'data: {"id":"chatcmpl-1","choices":[{"index":0,"delta":{"content":"是的，我在这里。有什么可以帮助您的吗？"},"finish_reason":"stop"}]}\n\ndata: [DONE]\n\n';
    const bytes = encoder.encode(payload);
    const runeStart = encoder.encode(payload.slice(0, payload.indexOf("可以"))).length;
    const chunks = [
      bytes.slice(0, runeStart + 1),
      bytes.slice(runeStart + 1, runeStart + 2),
      bytes.slice(runeStart + 2, runeStart + 3),
      bytes.slice(runeStart + 3),
    ];
    const fetchMock = vi.fn(async () => createChunkedSseResponse(chunks));
    vi.stubGlobal("fetch", fetchMock);

    const seen: string[] = [];
    const result = await streamChatCompletions(createHttpClient(), {
      agentId: "zhihui",
      messages: [{ role: "user", content: "你好" }],
      onChunk: (chunk) => seen.push(chunk),
    });

    expect(seen).toEqual(["是的，我在这里。有什么可以帮助您的吗？"]);
    expect(result.content).toBe("是的，我在这里。有什么可以帮助您的吗？");
  });
});
