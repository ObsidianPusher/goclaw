import { useState, useCallback, useEffect, useRef, useMemo } from "react";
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
import { useChatSessions } from "./hooks/use-chat-sessions";
import { useChatMessages } from "./hooks/use-chat-messages";
import { useChatSend } from "./hooks/use-chat-send";
import { isOwnSession, parseSessionKey } from "@/lib/session-key";
import { TaskPanel } from "@/components/chat/task-panel";
import { useWsEvent } from "@/hooks/use-ws-event";
import { Events } from "@/api/protocol";

export function ChatPage() {
  const { t } = useTranslation(["chat", "sidebar"]);
  const { sessionKey: urlSessionKey } = useParams<{ sessionKey: string }>();
  const navigate = useNavigate();
  const connected = useAuthStore((s) => s.connected);
  const userId = useAuthStore((s) => s.userId);
  const mobileSidebarOpen = useUiStore((s) => s.mobileSidebarOpen);
  const chatSidebarOpen = useUiStore((s) => s.mobileChatSidebarOpen);
  const setChatSidebarOpen = useUiStore((s) => s.setMobileChatSidebarOpen);

  const [scrollTrigger, setScrollTrigger] = useState(0);
  const [files, setFiles] = useState<AttachedFile[]>([]);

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

  const {
    sessions,
    loading: sessionsLoading,
    refresh: refreshSessions,
    buildNewSessionKey,
    deleteSession,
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
    teamTasks,
    sessionUsage,
    expectRun,
    addLocalMessage,
  } = useChatMessages(sessionKey, agentId);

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
  useEffect(() => {
    if (prevIsBusyRef.current && !isBusy) {
      scheduleSessionRefresh();
    }
    prevIsBusyRef.current = isBusy;
  }, [isBusy, scheduleSessionRefresh]);

  useEffect(() => {
    return () => {
      for (const timer of refreshTimersRef.current) {
        window.clearTimeout(timer);
      }
    };
  }, []);

  useWsEvent(
    Events.AGENT,
    useCallback((payload: unknown) => {
      const event = payload as { type?: string; sessionKey?: string };
      if (event?.sessionKey !== sessionKey) return;
      if (event.type === "run.completed" || event.type === "run.failed" || event.type === "run.cancelled") {
        scheduleSessionRefresh();
      }
    }, [sessionKey, scheduleSessionRefresh]),
  );

  const isOwn = !sessionKey || isOwnSession(sessionKey, userId);

  const handleMessageAdded = useCallback(
    (msg: { role: "user" | "assistant" | "tool"; content: string; timestamp?: number }, key?: string) => {
      addLocalMessage(msg, key);
    },
    [addLocalMessage],
  );

  const { send, abort, error: sendError } = useChatSend({
    agentId,
    onMessageAdded: handleMessageAdded,
    onExpectRun: expectRun,
  });

  const handleNewChat = useCallback(() => {
    navigate(`/chat/${encodeURIComponent(buildNewSessionKey())}`);
  }, [buildNewSessionKey, navigate]);

  const handleSessionSelect = useCallback(
    (key: string) => {
      const { agentId: parsed } = parseSessionKey(key);
      if (parsed) setAgentIdFallback(parsed);
      navigate(`/chat/${encodeURIComponent(key)}`);
    },
    [navigate],
  );

  const handleDeleteSession = useCallback(async (key: string) => {
    await deleteSession(key);
    if (key === sessionKey) {
      const next = sessions.find((s) => s.key !== key);
      if (next) {
        handleSessionSelect(next.key);
      } else {
        handleNewChat();
      }
    }
  }, [deleteSession, sessionKey, sessions, handleSessionSelect, handleNewChat]);

  const handleAgentChange = useCallback(
    (newAgentId: string) => {
      setAgentIdFallback(newAgentId);
      if (sessionKey) {
        navigate("/chat");
      }
    },
    [navigate],
  );

  const handleSend = useCallback(
    (message: string, sendFiles?: AttachedFile[]) => {
      let key = sessionKey;
      if (!key) {
        key = buildNewSessionKey();
        navigate(`/chat/${encodeURIComponent(key)}`, { replace: true });
      }
      send(message, key, sendFiles);
      setScrollTrigger((n) => n + 1);
    },
    [sessionKey, send, buildNewSessionKey, navigate],
  );

  const handleDropFiles = useCallback((dropped: File[]) => {
    setFiles((prev) => [...prev, ...dropped.map((f) => ({ file: f }))]);
  }, []);

  const handleAbort = useCallback(() => {
    abort(sessionKey);
  }, [abort, sessionKey]);

  const isMobile = useIsTablet();
  const [taskPanelOpen, setTaskPanelOpen] = useState(false);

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

  // Auto-open task panel when first task appears, auto-close when all done.
  const prevTaskCountRef = useRef(0);
  useEffect(() => {
    const prev = prevTaskCountRef.current;
    const curr = teamTasks.length;
    // Mobile/tablet should not auto-open an overlay panel that can block taps.
    if (!isMobile && prev === 0 && curr > 0) setTaskPanelOpen(true);
    if (curr === 0 && prev > 0) setTaskPanelOpen(false);
    prevTaskCountRef.current = curr;
  }, [teamTasks.length, isMobile]);

  useEffect(() => {
    // Defensive close: if task list is empty, never keep an interactive blocker.
    if (teamTasks.length === 0 && taskPanelOpen) {
      setTaskPanelOpen(false);
    }
  }, [teamTasks.length, taskPanelOpen]);

  useEffect(() => {
    // Mobile/tablet: disable side task panel to avoid full-screen click blockers.
    if (isMobile && taskPanelOpen) {
      setTaskPanelOpen(false);
    }
  }, [isMobile, taskPanelOpen]);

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

  const handleToggleTaskPanel = useCallback(() => {
    if (isMobile) return;
    setTaskPanelOpen((v) => !v);
  }, [isMobile]);

  return (
    <div className="relative flex h-full min-h-0 w-full overflow-hidden bg-[linear-gradient(180deg,color-mix(in_oklab,var(--color-primary)_6%,var(--color-background))_0%,var(--color-background)_24%,var(--color-background)_100%)]">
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
              onNewChat={handleNewChatMobile}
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
          onNewChat={handleNewChat}
        />
      )}

      {/* Main chat area */}
      <div className="flex min-h-0 min-w-0 flex-1 flex-col overflow-hidden">
        {isMobile && (
          <div className="relative z-[55] border-b border-border/70 bg-background/84 px-3 py-2 backdrop-blur-md landscape-compact">
            <div className="mx-auto flex w-full max-w-5xl items-center justify-between gap-3">
              <button
                onClick={() => setChatSidebarOpen(true)}
                className="pointer-events-auto inline-flex items-center gap-2 rounded-2xl border border-border/70 bg-card/88 px-3 py-2 text-sm font-medium text-foreground shadow-sm transition-colors hover:bg-accent hover:text-accent-foreground"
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

        <div>
          <ChatTopBar
            agentId={agentId}
            isRunning={isRunning}
            isBusy={isBusy}
            activity={activity}
            teamTasks={teamTasks}
            onToggleTaskPanel={handleToggleTaskPanel}
            taskPanelOpen={taskPanelOpen}
            usage={sessionUsage}
          />
        </div>

        {sendError && (
          <div className="border-b border-destructive/20 bg-destructive/10 px-4 py-2 text-sm text-destructive">
            {sendError}
          </div>
        )}

        <div className="relative min-h-0 flex-1 overflow-hidden">
          <div className="absolute inset-0 p-2 sm:p-3 lg:p-4 xl:p-5">
            <div className="grid h-full min-h-0 min-w-0 grid-rows-[minmax(0,1fr)_auto] overflow-hidden rounded-[1.4rem] border border-border/70 bg-background/88 shadow-[0_30px_70px_-42px_rgba(0,0,0,0.45)] backdrop-blur-xl lg:rounded-[1.85rem] lg:shadow-[0_36px_96px_-52px_rgba(0,0,0,0.48)]">
              <DropZone onDrop={handleDropFiles}>
                <div className="flex h-full min-h-0 min-w-0 flex-col">
                  <ChatThread
                    messages={messages}
                    streamText={streamText}
                    thinkingText={thinkingText}
                    toolStream={toolStream}
                    blockReplies={blockReplies}
                    activity={activity}
                    teamTasks={teamTasks}
                    isRunning={isRunning}
                    isBusy={isBusy}
                    loading={messagesLoading}
                    scrollTrigger={scrollTrigger}
                    onToggleTaskPanel={handleToggleTaskPanel}
                  />
                </div>
              </DropZone>

              {!isOwn ? (
                <div className="border-t border-border/70 bg-background/86 px-3 py-3 sm:px-4">
                  <div className="mx-auto flex w-full max-w-5xl items-center gap-2 rounded-2xl border border-border/70 bg-muted/50 px-4 py-3 text-sm text-muted-foreground shadow-sm">
                    <Eye className="h-4 w-4" />
                    {t("readOnly")}
                  </div>
                </div>
              ) : !agentConfirmed ? (
                <div className="border-t border-border/70 bg-background/86 px-3 py-3 sm:px-4">
                  <div className="mx-auto w-full max-w-5xl">
                    <AgentPickerPrompt onSelect={handleAgentChange} />
                  </div>
                </div>
              ) : (
                <ChatInput
                  onSend={handleSend}
                  onAbort={handleAbort}
                  isBusy={isBusy}
                  disabled={!connected}
                  files={files}
                  onFilesChange={setFiles}
                />
              )}
            </div>
          </div>
        </div>
      </div>

      {/* Mobile overlay backdrop — must render before TaskPanel so panel sits above */}
      {isMobile && taskPanelOpen && (
        <div className="absolute inset-0 z-20 bg-black/50" onClick={() => setTaskPanelOpen(false)} />
      )}

      {/* Task panel — toggleable sidebar on the right */}
      {!isMobile && (
        <TaskPanel tasks={teamTasks} open={taskPanelOpen} mobile={false} onClose={() => setTaskPanelOpen(false)} />
      )}
    </div>
  );
}
