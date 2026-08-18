import { useState, useCallback, useEffect, useRef, useMemo, useTransition } from "react";
import { useTranslation } from "react-i18next";
import { useParams, useNavigate } from "react-router";
import { Eye, PanelLeftOpen } from "lucide-react";
import { useAuthStore } from "@/stores/use-auth-store";
import { useUiStore } from "@/stores/use-ui-store";
import { useIsTablet } from "@/hooks/use-media-query";
import { cn } from "@/lib/utils";
import { ChatSidebar } from "./chat-sidebar";
import { ChatThread } from "./chat-thread";
import { ChatInput, type AttachedFile } from "@/components/chat/chat-input";
import { ChatTopBar } from "@/components/chat/chat-top-bar";
import { DropZone } from "@/components/chat/drop-zone";
import { AgentPickerPrompt } from "@/components/chat/agent-picker-prompt";
import { ConfirmDialog } from "@/components/shared/confirm-dialog";
import { useChatSessions } from "./hooks/use-chat-sessions";
import { useChatMessages } from "./hooks/use-chat-messages";
import { useChatSend } from "./hooks/use-chat-send";
import { isOwnSession, parseSessionKey } from "@/lib/session-key";
import { useAgents } from "@/pages/agents/hooks/use-agents";
import type { ChatMessage } from "@/types/chat";
import { toast } from "@/stores/use-toast-store";
import { useChatMessagesStore } from "@/stores/use-chat-messages-store";

export function ChatPage() {
  const { t } = useTranslation(["chat", "sidebar"]);
  const { sessionKey: urlSessionKey } = useParams<{ sessionKey: string }>();
  const navigate = useNavigate();
  const connected = useAuthStore((s) => s.connected);
  const userId = useAuthStore((s) => s.userId);
  const mobileSidebarOpen = useUiStore((s) => s.mobileSidebarOpen);
  const chatSidebarOpen = useUiStore((s) => s.mobileChatSidebarOpen);
  const setChatSidebarOpen = useUiStore((s) => s.setMobileChatSidebarOpen);
  const { agents } = useAgents();

  const [scrollTrigger, setScrollTrigger] = useState(0);
  const [files, setFiles] = useState<AttachedFile[]>([]);
  const [draftMessage, setDraftMessage] = useState<string | undefined>(undefined);
  const [deleteTarget, setDeleteTarget] = useState<{ transcriptIndex: number } | null>(null);
  const [deleteLoading, setDeleteLoading] = useState(false);
  const [, startTransition] = useTransition();

  // sessionKey derived from URL — single source of truth, no separate state
  const sessionKey = urlSessionKey ?? "";

  // Fallback agent ID used only when URL has no session key
  const [agentIdFallback, setAgentIdFallback] = useState("");

  // Agent is confirmed when URL has a session (agentId parsed) or user explicitly picked one
  const agentConfirmed = !!urlSessionKey || !!agentIdFallback;

  // Derive agentId from URL (source of truth), fallback to state when no session
  const agentId = useMemo(() => {
    if (urlSessionKey) {
      const { agentId: parsed } = parseSessionKey(urlSessionKey);
      if (parsed) return parsed;
    }
    return agentIdFallback;
  }, [urlSessionKey, agentIdFallback]);

  useEffect(() => {
    if (agentIdFallback) return;
    if (!agents.length) return;
    const preferred = agents.find((agent) => agent.is_default) ?? agents[0];
    if (preferred?.agent_key) {
      setAgentIdFallback(preferred.agent_key);
    }
  }, [agents, agentIdFallback]);

  const {
    sessions,
    loading: sessionsLoading,
    refresh: refreshSessions,
    buildNewSessionKey,
    deleteSession,
    patchSession,
    setPinned,
  } = useChatSessions(agentId);

  const {
    messages,
    streamText,
    thinkingText,
    toolStream,
    isRunning,
    isBusy,
    loading: messagesLoading,
    activity,
    blockReplies,
    sessionUsage,
    expectRun,
    cancelExpectedRun,
    loadHistory,
    addLocalMessage,
    removeLocalMessage,
    deleteMessageThread,
    resetSkipHistory,
  } = useChatMessages(sessionKey, agentId);
  const sessionStates = useChatMessagesStore((s) => s.sessions);

  const refreshTimersRef = useRef<number[]>([]);

  const scheduleSessionRefresh = useCallback(() => {
    refreshSessions();
    for (const timer of refreshTimersRef.current) {
      window.clearTimeout(timer);
    }
    refreshTimersRef.current = [
      window.setTimeout(() => refreshSessions(), 1200),
      window.setTimeout(() => refreshSessions(), 3500),
      window.setTimeout(() => refreshSessions(), 8000),
    ];
  }, [refreshSessions]);

  // Refresh sessions when all work completes (main agent + team tasks)
  const prevIsBusyRef = useRef(false);
  const prevSessionKeyRef = useRef(sessionKey);
  const completionSyncTokenRef = useRef(0);

  useEffect(() => {
    if (prevSessionKeyRef.current !== sessionKey) {
      prevSessionKeyRef.current = sessionKey;
      prevIsBusyRef.current = isBusy;
      completionSyncTokenRef.current += 1;
      return;
    }

    if (prevIsBusyRef.current && !isBusy) {
      const token = ++completionSyncTokenRef.current;
      scheduleSessionRefresh();
      void (async () => {
        let shouldScroll = true;
        try {
          await loadHistory();
        } catch {
          // Keep the live state if the post-completion reload fails.
        }
        if (completionSyncTokenRef.current !== token) {
          shouldScroll = false;
        }
        if (shouldScroll) {
          setScrollTrigger((n) => n + 1);
        }
      })();
    }

    prevIsBusyRef.current = isBusy;
  }, [isBusy, loadHistory, scheduleSessionRefresh, sessionKey]);

  useEffect(() => {
    return () => {
      for (const timer of refreshTimersRef.current) {
        window.clearTimeout(timer);
      }
    };
  }, []);

  const isOwn = !sessionKey || isOwnSession(sessionKey, userId);

  const handleMessageAdded = useCallback(
    (msg: { role: "user" | "assistant" | "tool"; content: string; timestamp?: number }, key?: string) => {
      addLocalMessage(msg, key);
    },
    [addLocalMessage],
  );

  const { send, abort, sending, error: sendError } = useChatSend({
    agentId,
    onMessageAdded: handleMessageAdded,
    onMessageRemoved: useCallback((messageId: string, key?: string) => {
      removeLocalMessage(messageId, key);
    }, [removeLocalMessage]),
    onExpectRun: expectRun,
    onNoRunStarted: useCallback((requestId, reason) => {
      cancelExpectedRun(requestId);
      if (reason === "injected") {
        toast.info(t("followUpQueuedTitle"), t("followUpQueuedDescription"));
      }
    }, [cancelExpectedRun, t]),
    onResetSkipHistory: resetSkipHistory,
  });

  const activeSessionLocked = !!sessionKey && !!sessionStates[sessionKey]?.isRunning;

  const isSessionLocked = useCallback((key: string) => {
    return !!sessionStates[key]?.isRunning;
  }, [sessionStates]);

  const guardLockedSessionMutation = useCallback((key?: string) => {
    if (!key || !isSessionLocked(key)) return false;
    toast.info(t("sessionMutationBusy"));
    return true;
  }, [isSessionLocked, t]);

  const handleNewChat = useCallback(() => {
    if (!agentId) {
      toast.info(t("selectAgent.title"));
      return;
    }
    startTransition(() => {
      navigate(`/chat/${encodeURIComponent(buildNewSessionKey())}`);
    });
  }, [agentId, buildNewSessionKey, navigate, t]);

  const handleSessionSelect = useCallback(
    (key: string) => {
      const { agentId: parsed } = parseSessionKey(key);
      if (parsed) setAgentIdFallback(parsed);
      startTransition(() => {
        navigate(`/chat/${encodeURIComponent(key)}`);
      });
    },
    [navigate],
  );

  const handleDeleteSession = useCallback(async (key: string) => {
    if (guardLockedSessionMutation(key)) return;
    await deleteSession(key);
    if (key === sessionKey) {
      const next = sessions.find((s) => s.key !== key);
      if (next) {
        handleSessionSelect(next.key);
      } else {
        handleNewChat();
      }
    }
  }, [deleteSession, guardLockedSessionMutation, sessionKey, sessions, handleSessionSelect, handleNewChat]);

  const handleAgentChange = useCallback(
    (newAgentId: string) => {
      if (activeSessionLocked) {
        toast.info(t("sessionMutationBusy"));
        return;
      }
      startTransition(() => {
        setAgentIdFallback(newAgentId);
        if (sessionKey) {
          navigate("/chat");
        }
      });
    },
    [activeSessionLocked, navigate, sessionKey, t],
  );

  const handleSend = useCallback(
    (message: string, sendFiles?: AttachedFile[]) => {
      if (!agentId) {
        toast.info(t("selectAgent.title"));
        return;
      }
      let key = sessionKey;
      if (!key) {
        key = buildNewSessionKey();
        navigate(`/chat/${encodeURIComponent(key)}`, { replace: true });
      }
      send(message, key, sendFiles);
      setDraftMessage(undefined);
      setScrollTrigger((n) => n + 1);
    },
    [agentId, sessionKey, send, buildNewSessionKey, navigate, t],
  );

  const handleDropFiles = useCallback((dropped: File[]) => {
    setFiles((prev) => [...prev, ...dropped.map((f) => ({ file: f }))]);
  }, []);

  const handleEditPrompt = useCallback((message: { content: string }) => {
    if (activeSessionLocked) {
      toast.info(t("deleteQuestionBusy"));
      return;
    }
    setDraftMessage(message.content);
    setFiles([]);
  }, [activeSessionLocked, t]);

  const handleDeletePrompt = useCallback((message: ChatMessage, transcriptIndex: number) => {
    if (message.role !== "user") return;
    if (activeSessionLocked) {
      toast.info(t("deleteQuestionBusy"));
      return;
    }
    if (transcriptIndex < 0) return;
    setDeleteTarget({ transcriptIndex });
  }, [activeSessionLocked, t]);

  const handleConfirmDelete = useCallback(async () => {
    if (!deleteTarget) {
      toast.error("删除失败", "未找到待删除目标");
      return;
    }
    const target = deleteTarget;
    setDeleteTarget(null);
    setDeleteLoading(true);
    try {
      await deleteMessageThread(target.transcriptIndex);
    } finally {
      setDeleteLoading(false);
    }
  }, [deleteMessageThread, deleteTarget]);

  const handleAbort = useCallback(() => {
    abort(sessionKey);
  }, [abort, sessionKey]);

  const isMobile = useIsTablet();
  useEffect(() => {
    if (!isMobile && chatSidebarOpen) {
      setChatSidebarOpen(false);
    }
  }, [isMobile, chatSidebarOpen, setChatSidebarOpen]);

  useEffect(() => {
    // Never keep two mobile drawers open at once.
    if (isMobile && mobileSidebarOpen && chatSidebarOpen) {
      setChatSidebarOpen(false);
    }
  }, [isMobile, mobileSidebarOpen, chatSidebarOpen, setChatSidebarOpen]);

  const handleSessionSelectMobile = useCallback(
    (key: string) => {
      handleSessionSelect(key);
      setChatSidebarOpen(false);
    },
    [handleSessionSelect],
  );

  const handleNewChatMobile = useCallback(() => {
    handleNewChat();
    setChatSidebarOpen(false);
  }, [handleNewChat]);

  return (
    <div className="relative flex h-full min-h-0 w-full overflow-hidden bg-[linear-gradient(180deg,color-mix(in_oklab,var(--color-primary)_4%,var(--color-background))_0%,color-mix(in_oklab,var(--color-background)_98%,white)_22%,var(--color-background)_100%)]">
      {/* Chat Sidebar */}
      {isMobile ? (
        <>
          {chatSidebarOpen && (
            <div
              className="absolute inset-0 z-20 bg-black/50"
              onClick={() => setChatSidebarOpen(false)}
            />
          )}
          <div
            className={cn(
              "absolute inset-y-0 left-0 z-30 safe-top safe-bottom transition-transform duration-200 ease-in-out",
              chatSidebarOpen ? "translate-x-0" : "-translate-x-full",
            )}
          >
            <ChatSidebar
              agentId={agentId}
              onAgentChange={handleAgentChange}
              sessions={sessions}
              sessionsLoading={sessionsLoading}
              activeSessionKey={sessionKey}
              onSessionSelect={handleSessionSelectMobile}
              onDeleteSession={handleDeleteSession}
              onRenameSession={patchSession}
              onTogglePinSession={setPinned}
              onNewChat={handleNewChatMobile}
              isSessionLocked={(session) => isSessionLocked(session.key)}
            />
          </div>
        </>
      ) : (
        <ChatSidebar
          agentId={agentId}
          onAgentChange={handleAgentChange}
          sessions={sessions}
          sessionsLoading={sessionsLoading}
          activeSessionKey={sessionKey}
          onSessionSelect={handleSessionSelect}
          onDeleteSession={handleDeleteSession}
          onRenameSession={patchSession}
          onTogglePinSession={setPinned}
          onNewChat={handleNewChat}
          isSessionLocked={(session) => isSessionLocked(session.key)}
        />
      )}

      {/* Main chat area */}
      <div className="flex min-h-0 min-w-0 flex-1 flex-col overflow-hidden">
        {isMobile && (
          <div className="relative z-[55] border-b border-border/60 bg-background/78 px-3 py-2.5 backdrop-blur-xl landscape-compact">
            <div className="mx-auto flex w-full max-w-5xl items-center justify-between gap-3">
              <button
                onClick={() => setChatSidebarOpen(true)}
                className="pointer-events-auto inline-flex items-center gap-2 rounded-2xl border border-border/70 bg-card/92 px-3 py-2 text-sm font-medium text-foreground shadow-[0_10px_24px_-18px_rgba(15,23,42,0.35)] transition-colors hover:bg-accent hover:text-accent-foreground"
                title={t("openSessions")}
              >
                <PanelLeftOpen className="h-4 w-4" />
                <span>{t("openSessions")}</span>
              </button>
              <span className="text-xs text-muted-foreground">
                {sessions.length} {t("sidebar:groups.conversations")}
              </span>
            </div>
          </div>
        )}

        <ChatTopBar
          agentId={agentId}
          isRunning={isRunning}
          isBusy={isBusy}
          activity={activity}
          usage={sessionUsage}
        />

        {sendError && (
          <div className="border-b border-destructive/20 bg-destructive/10 px-4 py-2 text-sm text-destructive">
            {sendError}
          </div>
        )}

        <div className="relative min-h-0 flex-1 overflow-hidden">
          <div className="absolute inset-0 px-2 py-2 sm:px-3 sm:py-3 lg:px-4 lg:py-4 xl:px-5 xl:py-5">
            <div className="grid h-full min-h-0 min-w-0 grid-rows-[minmax(0,1fr)_auto] overflow-hidden rounded-[1.2rem] border border-border/55 bg-background/72 shadow-[0_22px_54px_-36px_rgba(0,0,0,0.35)] backdrop-blur-2xl supports-[backdrop-filter]:bg-background/66 lg:rounded-[1.5rem] lg:shadow-[0_28px_72px_-44px_rgba(0,0,0,0.42)]">
              <DropZone onDrop={handleDropFiles}>
                <div className="flex h-full min-h-0 min-w-0 flex-col">
                  <ChatThread
                    messages={messages}
                    streamText={streamText}
                    thinkingText={thinkingText}
                    blockReplies={blockReplies}
                    toolStream={toolStream}
                    activity={activity}
                    isRunning={isRunning}
                    isBusy={isBusy}
                    loading={messagesLoading}
                    scrollTrigger={scrollTrigger}
                    disablePromptMutations={activeSessionLocked}
                    onEditPrompt={handleEditPrompt}
                    onDeletePrompt={handleDeletePrompt}
                  />
              </div>
            </DropZone>

              {!isOwn ? (
                <div className="border-t border-border/60 bg-background/70 px-2.5 py-2.5 sm:px-3 sm:py-3">
                  <div className="mx-auto flex w-full max-w-5xl items-center gap-2 rounded-2xl border border-border/55 bg-muted/35 px-3 py-2.5 text-sm text-muted-foreground shadow-none backdrop-blur-sm">
                    <Eye className="h-4 w-4" />
                    {t("readOnly")}
                  </div>
                </div>
              ) : !agentConfirmed ? (
                <div className="border-t border-border/60 bg-background/70 px-2.5 py-2.5 sm:px-3 sm:py-3">
                  <div className="mx-auto w-full max-w-5xl">
                    <AgentPickerPrompt onSelect={handleAgentChange} />
                  </div>
                </div>
              ) : (
                <ChatInput
                  onSend={handleSend}
                  onAbort={handleAbort}
                  isBusy={isBusy}
                  disabled={!connected || sending}
                  files={files}
                  onFilesChange={setFiles}
                  draftMessage={draftMessage}
                  onDraftConsumed={() => setDraftMessage(undefined)}
                />
              )}
            </div>
          </div>
        </div>
      </div>

      <ConfirmDialog
        open={!!deleteTarget}
        onOpenChange={(open) => { if (!open) setDeleteTarget(null); }}
        title={t("deleteQuestion")}
        description={t("deleteQuestionDescription")}
        confirmLabel={t("delete")}
        variant="destructive"
        onConfirm={handleConfirmDelete}
        loading={deleteLoading}
      />

    </div>
  );
}
