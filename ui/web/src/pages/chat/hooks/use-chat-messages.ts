import { useState, useEffect, useCallback, useRef } from "react";
import { useHttp, useWs } from "@/hooks/use-ws";
import { useWsEvent } from "@/hooks/use-ws-event";
import { Methods, Events } from "@/api/protocol";
import type { Message, SessionUsage } from "@/types/session";
import type { ChatMessage, AgentEventPayload, ToolStreamEntry, RunActivity, MediaItem } from "@/types/chat";
import { toFileUrl, mediaKindFromMime } from "@/lib/file-helpers";
import { transformHistoryMessages } from "@/adapters/chat-message.adapter";
import { isAgentEventForSession } from "@/lib/agent-event";
import { useChatMessagesStore } from "@/stores/use-chat-messages-store";
import { toast } from "@/stores/use-toast-store";
import { useRequestGuard } from "@/hooks/use-request-guard";
import { DeferredCompletionScheduler } from "./deferred-completion-scheduler";
import { shouldIgnoreRunningStatus } from "./chat-session-status";

// Stable empty array — avoids creating a new reference on every render inside
// Zustand selectors, which would trigger an infinite re-render loop (React #185).
const EMPTY_MESSAGES: ChatMessage[] = [];
const CHAT_SEND_ACTIVITY_TIMEOUT_MS = 5 * 60_000;
const CHAT_TERMINAL_RECOVERY_TIMEOUT_MS = 5 * 60_000;
const RUN_TERMINAL_FINALIZE_DELAY_MS = 250;
const DELETE_THREAD_ABORT_TIMEOUT_MS = 5000;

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
  const activeToolRunIdRef = useRef<string | null>(null);
  const activeToolMessageIdRef = useRef<string | null>(null);
  const agentIdRef = useRef(agentId);
  agentIdRef.current = agentId;
  const sessionKeyRef = useRef(sessionKey);
  sessionKeyRef.current = sessionKey;
  const activityRef = useRef<RunActivity | null>(null);
  const blockRepliesRef = useRef<ChatMessage[]>([]);
  const rafPendingRef = useRef(false);
  const rafHandleRef = useRef(0);
  const statusRefreshTimersRef = useRef<number[]>([]);
  const terminalRecoveryTimerRef = useRef<number | null>(null);
  const suppressedRunIdRef = useRef<string | null>(null);
  const pendingSendRequestIdRef = useRef<string | null>(null);
  const terminalCompletionSchedulerRef = useRef<DeferredCompletionScheduler<AgentEventPayload> | null>(null);
  const pendingTerminalEventRef = useRef<AgentEventPayload | null>(null);
  const terminalRunIdRef = useRef<string | null>(null);
  const historyRetryTimerRef = useRef<number | null>(null);
  const pendingRunSessionKeyRef = useRef<string | null>(null);
  const historyRequestGuard = useRequestGuard();
  const statusRefreshGuard = useRequestGuard();
  const { begin: beginHistoryRequest, isCurrent: isCurrentHistoryRequest } = historyRequestGuard;
  const { begin: beginStatusRefresh, isCurrent: isCurrentStatusRefresh } = statusRefreshGuard;

  // Add a local message optimistically.
  // `key` is optional: callers that know the target session key (e.g. new-chat
  // send flow, where the URL hasn't navigated yet) should pass it explicitly.
  const addLocalMessage = useCallback((msg: ChatMessage, key?: string) => {
    const targetKey = key ?? sessionKey;
    if (targetKey) {
      updateSessionMessages(targetKey, (prev) => [...prev, msg]);
    }
  }, [sessionKey, updateSessionMessages]);

  const removeLocalMessage = useCallback((messageId: string, key?: string) => {
    const targetKey = key ?? sessionKey;
    if (!targetKey || !messageId) return;
    updateSessionMessages(targetKey, (prev) => prev.filter((msg) => msg.id !== messageId));
  }, [sessionKey, updateSessionMessages]);

  const clearTransientRunState = useCallback(() => {
    terminalCompletionSchedulerRef.current?.cancel();
    pendingTerminalEventRef.current = null;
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
    activeToolRunIdRef.current = null;
    activeToolMessageIdRef.current = null;
    activityRef.current = null;
    blockRepliesRef.current = [];
    setSessionUsage(null);
    for (const timer of statusRefreshTimersRef.current) {
      window.clearTimeout(timer);
    }
    statusRefreshTimersRef.current = [];
    if (terminalRecoveryTimerRef.current) {
      window.clearTimeout(terminalRecoveryTimerRef.current);
      terminalRecoveryTimerRef.current = null;
    }
    pendingSendRequestIdRef.current = null;
    suppressedRunIdRef.current = null;
    terminalRunIdRef.current = null;
    pendingRunSessionKeyRef.current = null;
  }, [setActivity, setBlockReplies, setSessionRunning, setSessionStream, setSessionThinking]);

  const resetActiveRunPresentation = useCallback(() => {
    terminalCompletionSchedulerRef.current?.cancel();
    pendingTerminalEventRef.current = null;
    cancelAnimationFrame(rafHandleRef.current);
    rafPendingRef.current = false;
    setSessionStream(sessionKeyRef.current, null);
    setSessionThinking(sessionKeyRef.current, null);
    setToolStream([]);
    streamRef.current = "";
    thinkingRef.current = "";
    toolStreamRef.current = [];
    activeToolRunIdRef.current = null;
    activeToolMessageIdRef.current = null;
    activityRef.current = null;
    setActivity(null);
    blockRepliesRef.current = [];
    setBlockReplies([]);
  }, [setActivity, setBlockReplies, setSessionStream, setSessionThinking]);

  const completeActiveRunLifecycle = useCallback(() => {
    terminalCompletionSchedulerRef.current?.cancel();
    pendingTerminalEventRef.current = null;
    setSessionRunning(sessionKeyRef.current, false);
    runIdRef.current = null;
    pendingSendRequestIdRef.current = null;
    pendingRunSessionKeyRef.current = null;
    if (terminalRecoveryTimerRef.current) {
      window.clearTimeout(terminalRecoveryTimerRef.current);
      terminalRecoveryTimerRef.current = null;
    }
    terminalRunIdRef.current = null;
    resetActiveRunPresentation();
  }, [resetActiveRunPresentation, setSessionRunning]);

  const deferTerminalRunEvent = useCallback((event: AgentEventPayload) => {
    pendingTerminalEventRef.current = event;
    terminalCompletionSchedulerRef.current?.schedule(event);
  }, []);

  const refreshPendingTerminalCompletion = useCallback(() => {
    const pending = pendingTerminalEventRef.current;
    if (!pending) return;
    terminalCompletionSchedulerRef.current?.schedule(pending);
  }, []);

  const refreshActiveSendTimeout = useCallback(() => {
    const requestId = pendingSendRequestIdRef.current;
    if (!requestId) return;
    ws.resetTimeout(requestId, CHAT_SEND_ACTIVITY_TIMEOUT_MS);
  }, [ws]);

  const refreshSessionStatus = useCallback((delaysMs: number[] = [0]) => {
    if (!ws.isConnected || !sessionKeyRef.current) return;
    for (const timer of statusRefreshTimersRef.current) {
      window.clearTimeout(timer);
    }
    statusRefreshTimersRef.current = delaysMs.map((delay) =>
      window.setTimeout(() => {
        const requestId = beginStatusRefresh();
        ws.call<{ isRunning?: boolean; runId?: string; activity?: RunActivity; usage?: SessionUsage }>(
          Methods.CHAT_SESSION_STATUS,
          { sessionKey: sessionKeyRef.current },
        )
          .then((res) => {
            if (!isCurrentStatusRefresh(requestId)) return;
            if (!sessionKeyRef.current) return;
            setSessionUsage(res.usage ?? null);
            if (!shouldIgnoreRunningStatus(res.runId, terminalRunIdRef.current)) {
              setSessionRunning(sessionKeyRef.current, !!res.isRunning);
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
  }, [beginStatusRefresh, isCurrentStatusRefresh, setSessionRunning, ws]);

  const scheduleTerminalRecovery = useCallback((runId: string) => {
    if (terminalRecoveryTimerRef.current) {
      window.clearTimeout(terminalRecoveryTimerRef.current);
    }
    terminalRecoveryTimerRef.current = window.setTimeout(() => {
      if (!sessionKeyRef.current || runIdRef.current !== runId) return;
      refreshSessionStatus([0, 1200, 3500, 8000]);
    }, CHAT_TERMINAL_RECOVERY_TIMEOUT_MS);
  }, [refreshSessionStatus]);

  const deleteMessageThread = useCallback(async (transcriptIndex: number) => {
    const targetKey = sessionKeyRef.current;
    if (!targetKey) {
      toast.error("删除失败", "缺少会话键");
      return false;
    }

    const currentMessages = useChatMessagesStore.getState().sessions[targetKey]?.messages ?? [];
    if (transcriptIndex < 0 || transcriptIndex >= currentMessages.length) {
      toast.error("删除失败", `索引无效: ${transcriptIndex}`);
      return false;
    }
    const startIndex = transcriptIndex;
    if (currentMessages[startIndex]?.role !== "user") {
      toast.error("删除失败", "目标不是用户提问");
      return false;
    }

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

    const activeRunId = isRunning ? runIdRef.current : null;
    if (deleteToEnd && activeRunId) {
      suppressedRunIdRef.current = activeRunId;
      if (ws.isConnected) {
        try {
          await ws.call(Methods.CHAT_ABORT, { sessionKey: targetKey }, DELETE_THREAD_ABORT_TIMEOUT_MS);
        } catch {
          suppressedRunIdRef.current = null;
          // ignore abort errors; deletion already took effect locally
        }
      }
    }

    try {
      await http.delete(`/v1/sessions/${encodeURIComponent(targetKey)}/threads/${transcriptIndex}`);
      toast.success("删除成功");
    } catch (err) {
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

    window.setTimeout(() => {
      void (async () => {
        try {
          const res = await ws.call<{ messages: Message[] }>(Methods.CHAT_HISTORY, {
            agentId: agentIdRef.current,
            sessionKey: targetKey,
          });
          setSessionMessages(targetKey, transformHistoryMessages(res.messages ?? []));
        } catch {
          // ignore refresh failures; optimistic deletion already completed
        } finally {
          refreshSessionStatus([0, 150]);
        }
      })();
    }, 0);

    return true;
  }, [http, isRunning, refreshSessionStatus, setSessionMessages, updateSessionMessages, ws]);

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
    terminalCompletionSchedulerRef.current?.cancel();
    if (wasEmpty) {
      // Only skip history when a send is in flight (expectingRunRef). Selecting
      // an existing conversation from the sidebar must still load messages.
      if (expectingRunRef.current) {
        skipNextHistoryRef.current = true;
      }
      return;
    }

    // Clear skipNextHistory when switching sessions to prevent message loss
    skipNextHistoryRef.current = false;
    setSessionStream(sessionKey, null);
    setSessionThinking(sessionKey, null);
    setSessionRunning(sessionKey, false);
    setToolStream([]);
    setActivity(null);
    setBlockReplies([]);
    activeToolRunIdRef.current = null;
    activeToolMessageIdRef.current = null;
    runIdRef.current = null;
    expectingRunRef.current = false;
    streamRef.current = "";
    thinkingRef.current = "";
    toolStreamRef.current = [];
    activeToolRunIdRef.current = null;
    activeToolMessageIdRef.current = null;
    activityRef.current = null;
    blockRepliesRef.current = [];
    cancelAnimationFrame(rafHandleRef.current);
    rafPendingRef.current = false;
    setSessionUsage(null);
    suppressedRunIdRef.current = null;
    for (const timer of statusRefreshTimersRef.current) {
      window.clearTimeout(timer);
    }
    statusRefreshTimersRef.current = [];
  }, [sessionKey, setSessionStream, setSessionThinking, setSessionRunning]);

  // Load history
  const historyHasToolDetails = useCallback((msgs: Message[]) => {
    return msgs.some((msg) => msg.role === "assistant" && (msg.tool_calls?.length ?? 0) > 0);
  }, []);

  const loadHistory = useCallback(async (mediaItems?: MediaItem[], opts?: { requireToolDetails?: boolean }) => {
    if (!sessionKey) {
      setLoading(false);
      return false;
    }
    const requestId = beginHistoryRequest();
    setLoading(true);
    let shouldClearLoading = true;

    const fetchHistory = async () => {
      if (!ws.isConnected) {
        throw new Error("ws disconnected");
      }
      const res = await ws.call<{ messages: Message[] }>(Methods.CHAT_HISTORY, { agentId, sessionKey });
      if (!isCurrentHistoryRequest(requestId)) return false;
      const rawMessages = res.messages ?? [];
      if (opts?.requireToolDetails && !historyHasToolDetails(rawMessages)) {
        return false;
      }
      setSessionMessages(sessionKey, transformHistoryMessages(rawMessages, mediaItems));
      return true;
    };

    try {
      await fetchHistory();
    } catch {
      // If the socket is still reconnecting, retry shortly once so a session
      // click during transient disconnect can still open the history.
      shouldClearLoading = false;
      if (historyRetryTimerRef.current) {
        window.clearTimeout(historyRetryTimerRef.current);
      }
      historyRetryTimerRef.current = window.setTimeout(() => {
        void (async () => {
          try {
            await fetchHistory();
          } catch {
            // Keep existing state; user can retry by reselecting the session.
          } finally {
            if (isCurrentHistoryRequest(requestId)) {
              setLoading(false);
            }
          }
        })();
      }, 300);
      return false;
    } finally {
      if (shouldClearLoading && isCurrentHistoryRequest(requestId)) {
        setLoading(false);
      }
    }
  }, [agentId, beginHistoryRequest, historyHasToolDetails, isCurrentHistoryRequest, sessionKey, setSessionMessages, ws]);

  const finalizeTerminalRunEvent = useCallback((event: AgentEventPayload) => {
    pendingTerminalEventRef.current = null;
    terminalRunIdRef.current = event.runId;
    if (event.runId === suppressedRunIdRef.current) {
      clearTransientRunState();
      return;
    }

    const streamed = streamRef.current;
    switch (event.type) {
      case "run.completed": {
        const hadTools = toolStreamRef.current.length > 0;
        const thinking = thinkingRef.current || undefined;
        const rawMedia = event.payload?.media;
        const mediaItems: MediaItem[] | undefined = rawMedia?.length
          ? rawMedia.map((m) => ({
              path: toFileUrl(m.path),
              mimeType: m.content_type ?? "application/octet-stream",
              fileName: m.path.split("?")[0]?.split("/").pop() ?? "file",
              size: m.size,
              kind: mediaKindFromMime(m.content_type ?? ""),
            }))
          : undefined;
        if (streamed || hadTools) {
          completeActiveRunLifecycle();
          if (streamed) {
            updateSessionMessages(sessionKeyRef.current, (prev) => [
              ...prev,
              { role: "assistant", content: streamed, thinking, timestamp: Date.now(), mediaItems },
            ]);
          }
        } else {
          completeActiveRunLifecycle();
        }
        refreshSessionStatus([0, 1200, 3500, 8000]);
        break;
      }
      case "run.failed": {
        completeActiveRunLifecycle();
        updateSessionMessages(sessionKeyRef.current, (prev) => [
          ...prev,
          { role: "assistant", content: `Error: ${event.payload?.error ?? "Unknown error"}`, timestamp: Date.now() },
        ]);
        refreshSessionStatus([0, 1200, 3500, 8000]);
        break;
      }
      case "run.cancelled": {
        completeActiveRunLifecycle();
        if (streamed) {
          updateSessionMessages(sessionKeyRef.current, (prev) => [
            ...prev,
            { role: "assistant", content: streamed, timestamp: Date.now() },
          ]);
        } else {
          loadHistory();
        }
        refreshSessionStatus([0, 1200, 3500, 8000]);
        break;
      }
      default:
        break;
    }
  }, [
    clearTransientRunState,
    completeActiveRunLifecycle,
    loadHistory,
    refreshSessionStatus,
    updateSessionMessages,
  ]);

  useEffect(() => {
    if (!terminalCompletionSchedulerRef.current) {
      terminalCompletionSchedulerRef.current = new DeferredCompletionScheduler(
        RUN_TERMINAL_FINALIZE_DELAY_MS,
        finalizeTerminalRunEvent,
      );
      return () => {
        terminalCompletionSchedulerRef.current?.cancel();
        terminalCompletionSchedulerRef.current = null;
      };
    }
    terminalCompletionSchedulerRef.current.setHandler(finalizeTerminalRunEvent);
    return () => {
      terminalCompletionSchedulerRef.current?.cancel();
    };
  }, [finalizeTerminalRunEvent]);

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
      if (historyRetryTimerRef.current) {
        window.clearTimeout(historyRetryTimerRef.current);
        historyRetryTimerRef.current = null;
      }
      pendingRunSessionKeyRef.current = null;
      for (const timer of statusRefreshTimersRef.current) {
        window.clearTimeout(timer);
      }
      statusRefreshTimersRef.current = [];
    };
  }, [sessionKey, loadHistory, ws, refreshSessionStatus]);

  // Called before sending so event handler captures run.started
  const expectRun = useCallback((requestId?: string, expectedSessionKey?: string) => {
    expectingRunRef.current = true;
    pendingSendRequestIdRef.current = requestId ?? null;
    pendingRunSessionKeyRef.current = expectedSessionKey ?? null;
    refreshActiveSendTimeout();
  }, [refreshActiveSendTimeout]);

  const cancelExpectedRun = useCallback((requestId?: string) => {
    if (requestId && pendingSendRequestIdRef.current && pendingSendRequestIdRef.current !== requestId) {
      return;
    }
    expectingRunRef.current = false;
    pendingSendRequestIdRef.current = null;
    pendingRunSessionKeyRef.current = null;
  }, []);

  // Agent event handler
  const handleAgentEvent = useCallback(
    (payload: unknown) => {
      const event = payload as AgentEventPayload;
      if (!event) return;
      const expectedSessionKey = pendingRunSessionKeyRef.current;
      if (!isAgentEventForSession(event, sessionKeyRef.current, expectedSessionKey)) return;
      const eventSessionKey = event.sessionKey ?? expectedSessionKey ?? sessionKeyRef.current;
      refreshActiveSendTimeout();

      if (event.type === "session.compacted") {
        if (event.agentId !== agentIdRef.current) return;
        if (event.payload?.usage) {
          setSessionUsage(event.payload.usage);
        }
        refreshSessionStatus([0]);
        return;
      }

      if (!runIdRef.current && expectingRunRef.current && event.agentId === agentIdRef.current && event.runId) {
        runIdRef.current = event.runId;
        if (event.type !== "run.completed" && event.type !== "run.failed" && event.type !== "run.cancelled") {
          setSessionRunning(eventSessionKey, true);
        }
      }

      // Capture run.started
      if (event.type === "run.started" && event.agentId === agentIdRef.current) {
        if (expectingRunRef.current || event.runKind === "announce" || !runIdRef.current) {
          terminalCompletionSchedulerRef.current?.cancel();
          pendingTerminalEventRef.current = null;
          suppressedRunIdRef.current = null;
          terminalRunIdRef.current = null;
          if (terminalRecoveryTimerRef.current) {
            window.clearTimeout(terminalRecoveryTimerRef.current);
            terminalRecoveryTimerRef.current = null;
          }
          runIdRef.current = event.runId;
          expectingRunRef.current = false;
          pendingRunSessionKeyRef.current = null;
          setSessionRunning(eventSessionKey, true);
          setSessionStream(eventSessionKey, null);
          setSessionThinking(eventSessionKey, null);
          setToolStream([]);
          streamRef.current = "";
          thinkingRef.current = "";
          toolStreamRef.current = [];
          if (activeToolRunIdRef.current !== event.runId) {
            activeToolMessageIdRef.current = null;
          }
          activeToolRunIdRef.current = event.runId;
        }
        return;
      }

      if (!runIdRef.current || event.runId !== runIdRef.current) return;

      switch (event.type) {
        case "thinking": {
          refreshPendingTerminalCompletion();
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
          refreshPendingTerminalCompletion();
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
          refreshPendingTerminalCompletion();
          const entry: ToolStreamEntry = {
            toolCallId: event.payload?.id ?? "", runId: event.runId,
            name: event.payload?.name ?? "tool", arguments: event.payload?.arguments,
            phase: "calling", startedAt: Date.now(), updatedAt: Date.now(),
          };
          toolStreamRef.current = [...toolStreamRef.current, entry];
          setToolStream(toolStreamRef.current);
          if (activeToolRunIdRef.current !== event.runId) {
            activeToolRunIdRef.current = event.runId;
            activeToolMessageIdRef.current = null;
          }
          const toolMessageId = activeToolMessageIdRef.current ?? `tool-run:${event.runId}`;
          activeToolMessageIdRef.current = toolMessageId;
          updateSessionMessages(eventSessionKey, (prev) => {
            const idx = prev.findIndex((msg) => msg.id === toolMessageId);
            if (idx >= 0) {
              const current = prev[idx]!;
              const existingTools = current.toolDetails ?? [];
              const nextTools = existingTools.some((tool) => tool.toolCallId === entry.toolCallId)
                ? existingTools.map((tool) => (tool.toolCallId === entry.toolCallId ? entry : tool))
                : [...existingTools, entry];
              const next = [...prev];
              next[idx] = {
                ...current,
                toolDetails: nextTools,
                isStreaming: true,
                timestamp: current.timestamp ?? Date.now(),
              };
              return next;
            }
            return [
              ...prev,
              {
                id: toolMessageId,
                role: "assistant",
                content: "",
                timestamp: Date.now(),
                isStreaming: true,
                toolDetails: [entry],
              },
            ];
          });
          break;
        }
        case "tool.result": {
          refreshPendingTerminalCompletion();
          const isError = event.payload?.is_error;
          const resultId = event.payload?.id;
          const now = Date.now();
          toolStreamRef.current = toolStreamRef.current.map((t) =>
            t.toolCallId === resultId
              ? { ...t, phase: isError ? ("error" as const) : ("completed" as const), errorContent: isError ? event.payload?.content : undefined, result: event.payload?.result, updatedAt: now }
              : t,
          );
          setToolStream(toolStreamRef.current);
          const toolMessageId = activeToolMessageIdRef.current;
          if (toolMessageId) {
            updateSessionMessages(eventSessionKey, (prev) =>
              prev.map((msg) => {
                if (msg.id !== toolMessageId || msg.role !== "assistant" || !msg.toolDetails?.length) {
                  return msg;
                }
                return {
                  ...msg,
                  toolDetails: msg.toolDetails.map((tool) =>
                    tool.toolCallId === resultId
                      ? {
                          ...tool,
                          phase: isError ? ("error" as const) : ("completed" as const),
                          errorContent: isError ? event.payload?.content : undefined,
                          result: event.payload?.result,
                          updatedAt: now,
                        }
                      : tool,
                  ),
                  isStreaming: true,
                };
              }),
            );
          }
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
          scheduleTerminalRecovery(event.runId);
          deferTerminalRunEvent(event);
          break;
        }
        case "run.failed": {
          scheduleTerminalRecovery(event.runId);
          deferTerminalRunEvent(event);
          break;
        }
        case "run.cancelled": {
          scheduleTerminalRecovery(event.runId);
          deferTerminalRunEvent(event);
          break;
        }
      }
    },
    [
      deferTerminalRunEvent,
      refreshActiveSendTimeout,
      refreshPendingTerminalCompletion,
      scheduleTerminalRecovery,
    ],
  );

  useWsEvent(Events.AGENT, handleAgentEvent);

  const isBusy = isRunning;

  // Expose method to reset skipNextHistory flag on error recovery
  const resetSkipHistory = useCallback(() => {
    skipNextHistoryRef.current = false;
  }, []);

  return {
    messages, streamText, thinkingText, toolStream, isRunning, isBusy,
    loading, activity, blockReplies, sessionUsage, expectRun, cancelExpectedRun, loadHistory, addLocalMessage, removeLocalMessage, deleteMessageThread,
    resetSkipHistory,
  };
}
