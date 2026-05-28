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
  onNewChat: () => void;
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
  onNewChat,
}: ChatSidebarProps) {
  const { t } = useTranslation("chat");
  return (
    <div className="flex h-full min-h-0 w-[min(22rem,calc(100vw-1rem))] flex-col border-r border-border/70 bg-card/92 shadow-[0_24px_60px_-40px_rgba(0,0,0,0.45)] backdrop-blur-xl supports-[backdrop-filter]:bg-card/84">
      {/* Agent selector */}
      <div className="border-b border-border/70 p-3 sm:p-4">
        <AgentSelector value={agentId} onChange={onAgentChange} />
      </div>

      {/* New chat button */}
      <div className="p-3 pt-2 sm:p-4 sm:pt-3">
        <Button
          variant="outline"
          className="h-11 w-full justify-start gap-2 rounded-2xl border-border/70 bg-background/72"
          onClick={onNewChat}
        >
          <Plus className="h-4 w-4" />
          {t("newChat")}
        </Button>
      </div>

      {/* Session list */}
      <div className="flex-1 overflow-y-auto px-1 pb-3 touch-scroll">
        <SessionSwitcher
          sessions={sessions}
          activeKey={activeSessionKey}
          onSelect={onSessionSelect}
          onDelete={onDeleteSession}
          onRename={onRenameSession}
          loading={sessionsLoading}
        />
      </div>
    </div>
  );
});
