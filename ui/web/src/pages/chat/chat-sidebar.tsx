import { memo } from "react";
import { useTranslation } from "react-i18next";
import { Plus } from "lucide-react";
import { Button } from "@/components/ui/button";
import { AgentSelector } from "@/components/chat/agent-selector";
import { SessionSwitcher } from "@/components/chat/session-switcher";
import type { SessionInfo } from "@/types/session";

interface ChatSidebarProps {
  agentId: string;
  onAgentChange: (agentId: string) => void;
  sessions: SessionInfo[];
  sessionsLoading: boolean;
  activeSessionKey: string;
  onSessionSelect: (key: string) => void;
  onDeleteSession?: (key: string) => void;
  onRenameSession?: (key: string, updates: { label?: string }) => Promise<void> | void;
  onTogglePinSession?: (key: string, pinned: boolean) => Promise<void> | void;
  onNewChat: () => void;
  disabled?: boolean;
  isSessionLocked?: (session: SessionInfo) => boolean;
}

export const ChatSidebar = memo(function ChatSidebar({
  agentId,
  onAgentChange,
  sessions,
  sessionsLoading,
  activeSessionKey,
  onSessionSelect,
  onDeleteSession,
  onRenameSession,
  onTogglePinSession,
  onNewChat,
  disabled,
  isSessionLocked,
}: ChatSidebarProps) {
  const { t } = useTranslation("chat");
  return (
    <div className="flex h-full min-h-0 w-[min(21rem,calc(100vw-1rem))] flex-col border-r border-border/60 bg-card/84 shadow-[0_20px_52px_-38px_rgba(0,0,0,0.38)] backdrop-blur-xl supports-[backdrop-filter]:bg-card/76">
      {/* Agent selector */}
      <div className="border-b border-border/60 p-2.5 sm:p-3">
        <div className={disabled ? "pointer-events-none opacity-60" : undefined}>
          <AgentSelector value={agentId} onChange={onAgentChange} />
        </div>
      </div>

      {/* New chat button */}
      <div className="p-2.5 pt-2 sm:p-3 sm:pt-2.5">
        <Button
          variant="outline"
          className="h-10 w-full justify-start gap-2 rounded-2xl border-border/60 bg-background/62"
          onClick={onNewChat}
          disabled={disabled}
        >
          <Plus className="h-4 w-4" />
          {t("newChat")}
        </Button>
      </div>

      {/* Session list */}
      <div className="flex-1 overflow-y-auto px-1 pb-2 touch-scroll">
        <SessionSwitcher
          sessions={sessions}
          activeKey={activeSessionKey}
          onSelect={onSessionSelect}
          onDelete={onDeleteSession}
          onRename={onRenameSession}
          onTogglePin={onTogglePinSession}
          disabled={disabled}
          isSessionLocked={isSessionLocked}
          loading={sessionsLoading}
        />
      </div>
    </div>
  );
});
