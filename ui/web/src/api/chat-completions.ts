import { ApiError } from "./errors";
import type { HttpClient } from "./http-client";

export interface ChatCompletionMessage {
  role: "system" | "user" | "assistant";
  content: string;
}

interface ChatCompletionChunkChoice {
  delta?: {
    role?: string;
    content?: string;
  };
  finish_reason?: string | null;
}

interface ChatCompletionChunk {
  choices?: ChatCompletionChunkChoice[];
}

export interface StreamChatCompletionsOptions {
  agentId: string;
  sessionKey?: string;
  messages: ChatCompletionMessage[];
  signal?: AbortSignal;
  onChunk?: (chunk: string) => void;
}

export interface StreamChatCompletionsResult {
  content: string;
  finishReason: string | null;
}

export async function streamChatCompletions(
  http: HttpClient,
  options: StreamChatCompletionsOptions,
): Promise<StreamChatCompletionsResult> {
  const authHeaders = http.getAuthHeaders();
  const userId = authHeaders["X-GoClaw-User-Id"];
  const response = await fetch(http.rawUrl("/v1/chat/completions"), {
    method: "POST",
    headers: {
      ...authHeaders,
      "Content-Type": "application/json",
    },
    body: JSON.stringify({
      model: `agent:${options.agentId}`,
      ...(options.sessionKey ? { session_key: options.sessionKey } : {}),
      messages: options.messages,
      stream: true,
      ...(userId ? { user: userId } : {}),
    }),
    signal: options.signal,
  });

  if (!response.ok) {
    throw new ApiError("HTTP_ERROR", response.statusText);
  }
  if (!response.body) {
    throw new ApiError("HTTP_ERROR", "Streaming response body is unavailable");
  }

  const reader = response.body.getReader();
  const decoder = new TextDecoder();
  let buffer = "";
  let content = "";
  let finishReason: string | null = null;

  while (true) {
    const { value, done } = await reader.read();
    if (done) {
      buffer += decoder.decode();
      break;
    }
    buffer += decoder.decode(value, { stream: true });

    let boundary = buffer.indexOf("\n\n");
    while (boundary !== -1) {
      const frame = buffer.slice(0, boundary);
      buffer = buffer.slice(boundary + 2);
      const payload = parseSseData(frame);
      if (!payload) {
        boundary = buffer.indexOf("\n\n");
        continue;
      }
      if (payload === "[DONE]") {
        return { content, finishReason };
      }

      const chunk = JSON.parse(payload) as ChatCompletionChunk;
      const choice = chunk.choices?.[0];
      const delta = choice?.delta?.content ?? "";
      if (delta) {
        content += delta;
        options.onChunk?.(delta);
      }
      if (choice?.finish_reason) {
        finishReason = choice.finish_reason;
      }

      boundary = buffer.indexOf("\n\n");
    }
  }

  return { content, finishReason };
}

function parseSseData(frame: string): string | null {
  const lines = frame
    .split("\n")
    .map((line) => line.endsWith("\r") ? line.slice(0, -1) : line)
    .filter((line) => line.startsWith("data:"));
  if (lines.length === 0) return null;
  return lines.map((line) => line.startsWith("data: ") ? line.slice(6) : line.slice(5)).join("\n");
}
