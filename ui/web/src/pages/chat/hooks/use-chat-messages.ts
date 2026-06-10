import { useState, useEffect, useCallback, useRef } from "react";
import { useHttp, useWs } from "@/hooks/use-ws";
import { useWsEvent } from "@/hooks/use-ws-event";
import { Methods, Events } from "@/api/protocol";
import type { Message, SessionUsage } from "@/types/session";
import type { ChatMessage, AgentEventPayload, ToolStreamEntry, RunActivity, MediaItem } from "@/types/chat";
import { toFileUrl, mediaKindFromMime } from "@/lib/file-helpers";
import { transformHistoryMessages } from "@/adapters/chat-message.adapter";
import { useChatMessagesStore } from "@/stores/use-chat-messages-store";
import { toast } from "@/stores/use-toast-store";

// Stable empty array — avoids creating a new reference on every render inside
// Zustand selectors, which would trigger an infinite re-render loop (React #185).
const EMPTY_MESSAGES: ChatMessage[] = [];

/**
 * Manages chat message history and real-time streaming for a session.
 * Listens to "agent" events for chunks, tool calls, and run lifecycle.
 */
export function useChatMessages(sessionKey: string, agentId: string) {
  const ws = useWs();
  const http = useHttp();
  const messages = useChatMessagesStore((s) => sessionKey ? (s.sessions[sessionKey]?.messages ?? EMPTY_MESSAGES) : EMPTY_MESSAGES);
  const streamText = useChatMessagesStore((s) => sessionKey ? (s.sessions[sessionKey]?.streamText ?? null) : null);
  const thinkingText = useChatMessagesStore((s) => sessionKey ? (s.sessions[sessionKey]?.thinkingText ?? null) : null);
  const isRunning = useChatMessagesStore((s) => sessionKey ? (s.sessions[sessionKey]?.isRunning ?? false) : false);

  const setSessionMessages = useChatMessagesStore((s) => s.setSessionMessages);
  const updateSessionMessages = useChatMessagesStore((s) => s.updateSessionMessages);
  const setSessionStream = useChatMessagesStore((s) => s.setSessionStream);
  const setSessionThinking = useChatMessagesStore((s) => s.setSessionThinking);
  const setSessionRunning = useChatMessagesStore((s) => s.setSessionRunning);

  // Local state for non-persistent UI elements
  const [toolStream, setToolStream] = useState<ToolStreamEntry[]>([]);
  const [loading, setLoading] = useState(false);
  const [activity, setActivity] = useState<RunActivity | null>(null);
  const [blockReplies, setBlockReplies] = useState<ChatMessage[]>([]);
  const [sessionUsage, setSessionUsage] = useState<SessionUsage | null>(null);

  // Refs for values accessed inside event handler to avoid stale closures
  const runIdRef = useRef<string | null>(null);
  const expectingRunRef = useRef(false);
  const streamRef = useRef("");
  const thinkingRef = useRef("");
  const toolStreamRef = useRef<ToolStreamEntry[]>([]);
  const agentIdRef = useRef(agentId);
  agentIdRef.current = agentId;
  const sessionKeyRef = useRef(sessionKey);
  sessionKeyRef.current = sessionKey;
  const activityRef = useRef<RunActivity | null>(null);
  const blockRepliesRef = useRef<ChatMessage[]>([]);
  const rafPendingRef = useRef(false);
  const rafHandleRef = useRef(0);
  const statusRefreshTimersRef = useRef<number[]>([]);
  const suppressNextFinalizationRef = useRef(false);

  // Add a local message optimistically.
  // `key` is optional: callers that know the target session key (e.g. new-chat
  // send flow, where the URL hasn't navigated yet) should pass it explicitly.
  const addLocalMessage = useCallback((msg: ChatMessage, key?: string) => {
    const targetKey = key ?? sessionKey;
    if (targetKey) {
      updateSessionMessages(targetKey, (prev) => [...prev, msg]);
    }
  }, [sessionKey, updateSessionMessages]);

  const clearTransientRunState = useCallback(() => {
    cancelAnimationFrame(rafHandleRef.current);
    rafPendingRef.current = false;
    setSessionRunning(sessionKeyRef.current, false);
    setSessionStream(sessionKeyRef.current, null);
    setSessionThinking(sessionKeyRef.current, null);
    setToolStream([]);
    setActivity(null);
    setBlockReplies([]);
    runIdRef.current = null;
    expectingRunRef.current = false;
    streamRef.current = "";
    thinkingRef.current = "";
    toolStreamRef.current = [];
    activityRef.current = null;
    blockRepliesRef.current = [];
    setSessionUsage(null);
    for (const timer of statusRefreshTimersRef.current) {
      window.clearTimeout(timer);
    }
    statusRefreshTimersRef.current = [];
  }, [setActivity, setBlockReplies, setSessionRunning, setSessionStream, setSessionThinking]);

  const deleteMessageThread = useCallback(async (transcriptIndex: number) => {
    const targetKey = sessionKeyRef.current;
    if (!targetKey) {
      console.warn("[chat.delete] missing session key");
      toast.error("删除失败", "缺少会话键");
      return false;
    }

    const currentMessages = useChatMessagesStore.getState().sessions[targetKey]?.messages ?? [];
    if (transcriptIndex < 0 || transcriptIndex >= currentMessages.length) {
      console.warn("[chat.delete] invalid transcript index", { targetKey, transcriptIndex, currentLength: currentMessages.length });
      toast.error("删除失败", `索引无效: ${transcriptIndex}`);
      return false;
    }
    const startIndex = transcriptIndex;
    if (currentMessages[startIndex]?.role !== "user") {
      console.warn("[chat.delete] target is not user message", { targetKey, transcriptIndex, role: currentMessages[startIndex]?.role, message: currentMessages[startIndex] });
      toast.error("删除失败", "目标不是用户提问");
      return false;
    }

    console.info("[chat.delete] request start", {
      targetKey,
      transcriptIndex,
      content: currentMessages[startIndex]?.content,
    });

    let endIndex = startIndex + 1;
    while (endIndex < currentMessages.length && currentMessages[endIndex]?.role !== "user") {
      endIndex += 1;
    }
    const deleteToEnd = endIndex >= currentMessages.length;

    updateSessionMessages(targetKey, (prev) => {
      const start = transcriptIndex;
      if (start < 0 || start >= prev.length || prev[start]?.role !== "user") return prev;

      let end = start + 1;
      while (end < prev.length && prev[end]?.role !== "user") {
        end += 1;
      }
      return [...prev.slice(0, start), ...prev.slice(end)];
    });

    if (deleteToEnd) {
      suppressNextFinalizationRef.current = true;
      clearTransientRunState();
      if (ws.isConnected) {
        try {
          await ws.call(Methods.CHAT_ABORT, { sessionKey: targetKey });
        } catch {
          // ignore abort errors; deletion already took effect locally
        }
      }
    }

    try {
      await http.delete(`/v1/sessions/${encodeURIComponent(targetKey)}/threads/${transcriptIndex}`);
      console.info("[chat.delete] request success", { targetKey, transcriptIndex });
      const res = await ws.call<{ messages: Message[] }>(Methods.CHAT_HISTORY, {
        agentId: agentIdRef.current,
        sessionKey: targetKey,
      });
      setSessionMessages(targetKey, transformHistoryMessages(res.messages ?? []));
      toast.success("删除成功");
    } catch (err) {
      console.error("[chat.delete] request failed", {
        targetKey,
        transcriptIndex,
        error: err instanceof Error ? {
          name: err.name,
          message: err.message,
          ...(typeof err === "object" && err !== null && "code" in err ? { code: (err as { code?: string }).code } : {}),
          ...(typeof err === "object" && err !== null && "details" in err ? { details: (err as { details?: unknown }).details } : {}),
        } : err,
      });
      // Reload from server so optimistic state does not drift on failure.
      try {
        const res = await ws.call<{ messages: Message[] }>(Methods.CHAT_HISTORY, {
          agentId: agentIdRef.current,
          sessionKey: targetKey,
        });
        setSessionMessages(targetKey, transformHistoryMessages(res.messages ?? []));
      } catch {
        // ignore secondary failure
      }
      toast.error("删除失败", err instanceof Error ? err.message : "请求未成功执行");
      return false;
    }

    return true;
  }, [clearTransientRunState, http, setSessionMessages, updateSessionMessages, ws]);

  // When transitioning from empty to a new session key (new-chat send flow),
  // skip the next loadHistory() call. The optimistic user message is already
  // in state, and loadHistory() would race with chat.send — potentially
  // returning empty history before the server persists the message.
  const skipNextHistoryRef = useRef(false);

  // Reset streaming/run state when session changes
  const prevKeyRef = useRef(sessionKey);
  useEffect(() => {
    if (sessionKey === prevKeyRef.current) return;
    const wasEmpty = !prevKeyRef.current;
    prevKeyRef.current = sessionKey;
    if (wasEmpty) {
      // Only skip history when a send is in flight (expectingRunRef). Selecting
      // an existing conversation from the sidebar must still load messages.
      if (expectingRunRef.current) {
        skipNextHistoryRef.current = true;
      }
      return;
    }

    setSessionStream(sessionKey, null);
    setSessionThinking(sessionKey, null);
    setSessionRunning(sessionKey, false);
    setToolStream([]);
    setActivity(null);
    setBlockReplies([]);
    runIdRef.current = null;
    expectingRunRef.current = false;
    streamRef.current = "";
    thinkingRef.current = "";
    toolStreamRef.current = [];
    activityRef.current = null;
    blockRepliesRef.current = [];
    cancelAnimationFrame(rafHandleRef.current);
    rafPendingRef.current = false;
    setSessionUsage(null);
    for (const timer of statusRefreshTimersRef.current) {
      window.clearTimeout(timer);
    }
    statusRefreshTimersRef.current = [];
  }, [sessionKey, setSessionStream, setSessionThinking, setSessionRunning]);

  const refreshSessionStatus = useCallback((delaysMs: number[] = [0]) => {
    if (!ws.isConnected || !sessionKeyRef.current) return;
    for (const timer of statusRefreshTimersRef.current) {
      window.clearTimeout(timer);
    }
    statusRefreshTimersRef.current = delaysMs.map((delay) =>
      window.setTimeout(() => {
        ws.call<{ isRunning?: boolean; runId?: string; activity?: RunActivity; usage?: SessionUsage }>(
          Methods.CHAT_SESSION_STATUS,
          { sessionKey: sessionKeyRef.current },
        )
          .then((res) => {
            if (!sessionKeyRef.current) return;
            setSessionUsage(res.usage ?? null);
            if (res.isRunning) {
              setSessionRunning(sessionKeyRef.current, true);
            }
            if (res.runId) {
              runIdRef.current = res.runId;
            }
            if (res.activity) {
              activityRef.current = res.activity;
              setActivity(res.activity);
            } else if (!res.isRunning) {
              activityRef.current = null;
              setActivity(null);
            }
          })
          .catch((err) => console.error("[useChatMessages] session status failed:", err));
      }, delay),
    );
  }, [ws, setSessionRunning]);

  // Load history
  const loadHistory = useCallback(async (mediaItems?: MediaItem[]) => {
    if (!ws.isConnected || !sessionKey) { setLoading(false); return; }
    try {
      const res = await ws.call<{ messages: Message[] }>(Methods.CHAT_HISTORY, { agentId, sessionKey });
      setSessionMessages(sessionKey, transformHistoryMessages(res.messages ?? [], mediaItems));
    } catch { /* will retry */ } finally { setLoading(false); }
  }, [ws, agentId, sessionKey, setSessionMessages]);

  // Load history + restore running state when session changes
  useEffect(() => {
      if (sessionKey) {
      // Skip loadHistory for new-chat flow (empty → key) to avoid racing
      // with chat.send. The optimistic user message is already displayed.
      if (skipNextHistoryRef.current) {
        skipNextHistoryRef.current = false;
      } else {
        loadHistory();
      }
      refreshSessionStatus();
    }
    return () => {
      for (const timer of statusRefreshTimersRef.current) {
        window.clearTimeout(timer);
      }
      statusRefreshTimersRef.current = [];
    };
  }, [sessionKey, loadHistory, ws, refreshSessionStatus]);

  // Called before sending so event handler captures run.started
  const expectRun = useCallback(() => { expectingRunRef.current = true; }, []);

  // Agent event handler
  const handleAgentEvent = useCallback(
    (payload: unknown) => {
      const event = payload as AgentEventPayload;
      if (!event) return;
      if (event.channel && event.channel !== "ws" && !event.runKind) return;
      if (event.sessionKey && event.sessionKey !== sessionKeyRef.current) return;

      // Capture run.started
      if (event.type === "run.started" && event.agentId === agentIdRef.current) {
        if (expectingRunRef.current || event.runKind === "announce") {
          suppressNextFinalizationRef.current = false;
          runIdRef.current = event.runId;
          expectingRunRef.current = false;
          setSessionRunning(sessionKeyRef.current, true);
          setSessionStream(sessionKeyRef.current, null);
          setSessionThinking(sessionKeyRef.current, null);
          setToolStream([]);
          streamRef.current = "";
          thinkingRef.current = "";
          toolStreamRef.current = [];
        }
        return;
      }

      if (!runIdRef.current || event.runId !== runIdRef.current) return;

      switch (event.type) {
        case "thinking": {
          thinkingRef.current += event.payload?.content ?? "";
          if (!rafPendingRef.current) {
            rafPendingRef.current = true;
            rafHandleRef.current = requestAnimationFrame(() => {
              rafPendingRef.current = false;
              setSessionThinking(sessionKeyRef.current, thinkingRef.current);
              setSessionStream(sessionKeyRef.current, streamRef.current);
            });
          }
          break;
        }
        case "chunk": {
          streamRef.current += event.payload?.content ?? "";
          if (!rafPendingRef.current) {
            rafPendingRef.current = true;
            rafHandleRef.current = requestAnimationFrame(() => {
              rafPendingRef.current = false;
              setSessionStream(sessionKeyRef.current, streamRef.current);
              setSessionThinking(sessionKeyRef.current, thinkingRef.current);
            });
          }
          break;
        }
        case "tool.call": {
          const entry: ToolStreamEntry = {
            toolCallId: event.payload?.id ?? "", runId: event.runId,
            name: event.payload?.name ?? "tool", arguments: event.payload?.arguments,
            phase: "calling", startedAt: Date.now(), updatedAt: Date.now(),
          };
          toolStreamRef.current = [...toolStreamRef.current, entry];
          setToolStream(toolStreamRef.current);
          break;
        }
        case "tool.result": {
          const isError = event.payload?.is_error;
          const resultId = event.payload?.id;
          const now = Date.now();
          toolStreamRef.current = toolStreamRef.current.map((t) =>
            t.toolCallId === resultId
              ? { ...t, phase: isError ? ("error" as const) : ("completed" as const), errorContent: isError ? event.payload?.content : undefined, result: event.payload?.result, updatedAt: now }
              : t,
          );
          setToolStream(toolStreamRef.current);
          break;
        }
        case "block.reply": {
          const content = event.payload?.content ?? "";
          if (content) {
            const blockMsg: ChatMessage = { role: "assistant", content, timestamp: Date.now(), isBlockReply: true };
            blockRepliesRef.current = [...blockRepliesRef.current, blockMsg];
            setBlockReplies(blockRepliesRef.current);
          }
          break;
        }
        case "activity": {
          const phase = event.payload?.phase as RunActivity["phase"];
          if (phase) {
            const newActivity: RunActivity = { phase, tool: event.payload?.tool as string | undefined, tools: event.payload?.tools as string[] | undefined, iteration: event.payload?.iteration as number | undefined };
            activityRef.current = newActivity; setActivity(newActivity);
          }
          break;
        }
        case "run.retrying": {
          activityRef.current = { phase: "retrying", retryAttempt: Number(event.payload?.attempt) || 0, retryMax: Number(event.payload?.maxAttempts) || 0 };
          setActivity(activityRef.current);
          break;
        }
        case "run.completed": {
          if (suppressNextFinalizationRef.current) {
            suppressNextFinalizationRef.current = false;
            clearTransientRunState();
            break;
          }
          cancelAnimationFrame(rafHandleRef.current); rafPendingRef.current = false;
          setSessionRunning(sessionKeyRef.current, false);
          runIdRef.current = null;
          const hadTools = toolStreamRef.current.length > 0;
          const streamed = streamRef.current;
          const thinking = thinkingRef.current || undefined;
          setSessionStream(sessionKeyRef.current, null);
          setSessionThinking(sessionKeyRef.current, null);
          setToolStream([]);
          streamRef.current = "";
          thinkingRef.current = "";
          toolStreamRef.current = [];
          activityRef.current = null;
          setActivity(null);
          blockRepliesRef.current = [];
          setBlockReplies([]);
          const rawMedia = event.payload?.media;
          const mediaItems: MediaItem[] | undefined = rawMedia?.length
            ? rawMedia.map((m) => ({ path: toFileUrl(m.path), mimeType: m.content_type ?? "application/octet-stream", fileName: m.path.split("?")[0]?.split("/").pop() ?? "file", size: m.size, kind: mediaKindFromMime(m.content_type ?? "") }))
            : undefined;
          if (streamed && !hadTools) {
            updateSessionMessages(sessionKeyRef.current, (prev) => [...prev, { role: "assistant", content: streamed, thinking, timestamp: Date.now(), mediaItems }]);
          } else { loadHistory(mediaItems); }
          refreshSessionStatus([0, 1200, 3500, 8000]);
          break;
        }
        case "run.failed": {
          if (suppressNextFinalizationRef.current) {
            suppressNextFinalizationRef.current = false;
            clearTransientRunState();
            break;
          }
          cancelAnimationFrame(rafHandleRef.current); rafPendingRef.current = false;
          setSessionRunning(sessionKeyRef.current, false);
          runIdRef.current = null;
          setSessionStream(sessionKeyRef.current, null);
          setSessionThinking(sessionKeyRef.current, null);
          setToolStream([]);
          streamRef.current = "";
          thinkingRef.current = "";
          activityRef.current = null;
          setActivity(null);
          blockRepliesRef.current = [];
          setBlockReplies([]);
          updateSessionMessages(sessionKeyRef.current, (prev) => [...prev, { role: "assistant", content: `Error: ${event.payload?.error ?? "Unknown error"}`, timestamp: Date.now() }]);
          refreshSessionStatus([0, 1200, 3500, 8000]);
          break;
        }
        case "run.cancelled": {
          if (suppressNextFinalizationRef.current) {
            suppressNextFinalizationRef.current = false;
            clearTransientRunState();
            break;
          }
          cancelAnimationFrame(rafHandleRef.current); rafPendingRef.current = false;
          setSessionRunning(sessionKeyRef.current, false);
          runIdRef.current = null;
          const streamed = streamRef.current;
          setSessionStream(sessionKeyRef.current, null);
          setSessionThinking(sessionKeyRef.current, null);
          setToolStream([]);
          streamRef.current = "";
          thinkingRef.current = "";
          toolStreamRef.current = [];
          activityRef.current = null;
          setActivity(null);
          blockRepliesRef.current = [];
          setBlockReplies([]);
          if (streamed) {
            updateSessionMessages(sessionKeyRef.current, (prev) => [...prev, { role: "assistant", content: streamed, timestamp: Date.now() }]);
          } else { loadHistory(); }
          refreshSessionStatus([0, 1200, 3500, 8000]);
          break;
        }
      }
    },
    [clearTransientRunState, loadHistory, refreshSessionStatus, setSessionRunning, setSessionStream, setSessionThinking, updateSessionMessages],
  );

  useWsEvent(Events.AGENT, handleAgentEvent);

  const isBusy = isRunning;

  return {
    messages, streamText, thinkingText, toolStream, isRunning, isBusy,
    loading, activity, blockReplies, sessionUsage, expectRun, loadHistory, addLocalMessage, deleteMessageThread,
  };
}
