import { useState, useEffect } from "react";
import { useTranslation } from "react-i18next";
import { Loader2, Bot, Users, PanelRightOpen, PanelRightClose } from "lucide-react";
import { useHttp } from "@/hooks/use-ws";
import { useAuthStore } from "@/stores/use-auth-store";
import type { RunActivity, ActiveTeamTask } from "@/types/chat";
import type { AgentData } from "@/types/agent";
import type { SessionUsage } from "@/types/session";

interface ChatTopBarProps {
  agentId: string;
  isRunning: boolean;
  isBusy: boolean;
  activity: RunActivity | null;
  teamTasks: ActiveTeamTask[];
  onToggleTaskPanel?: () => void;
  taskPanelOpen?: boolean;
  /** Current session persisted usage — when provided, the bar renders a context-usage badge. */
  usage?: SessionUsage | null;
}

const phaseLabels: Record<RunActivity["phase"], string> = {
  thinking: "Thinking…",
  tool_exec: "Running tool…",
  streaming: "Responding…",
  compacting: "Compacting…",
  retrying: "Retrying…",
  leader_processing: "Processing team results…",
};

export function ChatTopBar({
  agentId,
  isRunning,
  isBusy,
  activity,
  teamTasks,
  onToggleTaskPanel,
  taskPanelOpen,
  usage: sessionUsage,
}: ChatTopBarProps) {
  const http = useHttp();
  const { t } = useTranslation("chat");
  const connected = useAuthStore((s) => s.connected);
  const [agent, setAgent] = useState<{ name: string; emoji?: string } | null>(null);

  // Fetch agent display info (lightweight, cached per agentId)
  useEffect(() => {
    if (!connected || !agentId) return;
    setAgent(null);
    http
      .get<{ agents: AgentData[] }>("/v1/agents")
      .then((res) => {
        const found = (res.agents ?? []).find((a) => a.agent_key === agentId);
        if (found) {
          const emoji = found.emoji || undefined;
          setAgent({ name: found.display_name || found.agent_key, emoji });
        } else {
          setAgent({ name: agentId });
        }
      })
      .catch(() => setAgent({ name: agentId }));
  }, [http, connected, agentId]);

  const displayName = agent?.name ?? agentId;
  const emoji = agent?.emoji;
  const PanelIcon = taskPanelOpen ? PanelRightClose : PanelRightOpen;

  // Context-usage badge: only renders when the caller passes a session with
  // both estimatedTokens (Phase 4 ContextStage output) and contextWindow.
  // `percent` drives the color ramp so operators spot near-limit sessions.
  const usage = (() => {
    if (!sessionUsage || !sessionUsage.contextWindow || sessionUsage.contextWindow <= 0) {
      return null;
    }
    const used = sessionUsage.estimatedTokens ?? 0;
    const max = sessionUsage.contextWindow;
    const percent = Math.min(100, Math.round((used / max) * 100));
    const color =
      percent >= 90 ? "text-destructive" : percent >= 75 ? "text-amber-600 dark:text-amber-400" : "text-muted-foreground";
    return { used, max, percent, color };
  })();

  // Last compaction timestamp ships in sessions.metadata JSONB (Phase 5 follow-up,
  // keyed "last_compaction_at"). Parsed lazily so bad data doesn't crash the bar.
  const lastCompaction = (() => {
    const raw = sessionUsage?.lastCompactionAt;
    if (!raw) return null;
    const d = new Date(raw);
    if (isNaN(d.getTime())) return null;
    return d;
  })();

  return (
    <div className="border-b border-border/70 bg-background/78 px-3 py-2.5 backdrop-blur-md supports-[backdrop-filter]:bg-background/72 sm:px-4 sm:py-3 lg:px-5">
      <div className="mx-auto grid w-full max-w-5xl grid-cols-[minmax(0,1fr)_auto] items-center gap-3">
      <div className="flex min-w-0 items-center gap-2.5 sm:gap-3">
        {emoji ? (
          <span className="flex h-9 w-9 items-center justify-center rounded-2xl border border-border/70 bg-card text-lg shadow-sm sm:h-10 sm:w-10">{emoji}</span>
        ) : (
          <span className="flex h-9 w-9 items-center justify-center rounded-2xl border border-border/70 bg-card text-muted-foreground shadow-sm sm:h-10 sm:w-10">
            <Bot className="h-4.5 w-4.5" />
          </span>
        )}
        <div className="min-w-0">
          <div className="truncate text-sm font-semibold">{displayName || t("newChat")}</div>
          <div className="text-xs text-muted-foreground">
            {connected ? (isBusy ? t("status.busy", { defaultValue: "忙着干活中" }) : t("status.ready", { defaultValue: "待命中" })) : t("status.offline", { defaultValue: "网断了，但 UI 先别摆烂" })}
          </div>
        </div>
      </div>

      <div className="flex flex-wrap items-center justify-end gap-2">
        {usage && (
          <div
            className={`hidden sm:flex items-center gap-1.5 rounded-full border border-border/70 bg-card px-2.5 py-1 text-[11px] ${usage.color}`}
            title={t("contextUsage.tooltip", {
              used: usage.used.toLocaleString(),
              max: usage.max.toLocaleString(),
              percent: usage.percent,
              compactions: sessionUsage?.compactionCount ?? 0,
              lastCompact: lastCompaction ? lastCompaction.toLocaleString() : t("contextUsage.never"),
            })}
          >
            <span className="font-mono">
              {usage.used.toLocaleString()}/{usage.max.toLocaleString()}
            </span>
            <span className="opacity-70">({usage.percent}%)</span>
          </div>
        )}
        {isRunning ? (
          <div className="flex items-center gap-1.5 rounded-full border border-border/70 bg-card px-2.5 py-1 text-xs text-muted-foreground">
            <span>{activity ? phaseLabels[activity.phase] : "Running…"}</span>
            <Loader2 className="h-3.5 w-3.5 animate-spin" />
          </div>
        ) : isBusy ? (
          <button
            type="button"
            onClick={onToggleTaskPanel}
            className="flex items-center gap-1.5 rounded-full border border-border/70 bg-card px-2.5 py-1 text-xs text-muted-foreground transition-colors hover:bg-accent hover:text-accent-foreground"
          >
            <Users className="h-3.5 w-3.5" />
            <span>Team: {teamTasks.length} task{teamTasks.length > 1 ? "s" : ""} active</span>
            <Loader2 className="h-3.5 w-3.5 animate-spin" />
          </button>
        ) : (
          <span className="rounded-full border border-border/50 bg-card/80 px-2.5 py-1 text-xs text-muted-foreground/80">Ready</span>
        )}

        {teamTasks.length > 0 && (
          <button
            type="button"
            onClick={onToggleTaskPanel}
            className="relative rounded-2xl border border-border/70 bg-card p-2 text-muted-foreground transition-colors hover:bg-accent hover:text-accent-foreground"
            title={taskPanelOpen ? "Close task panel" : "Open task panel"}
          >
            <PanelIcon className="h-4 w-4" />
          </button>
        )}
      </div>
      </div>
    </div>
  );
}
