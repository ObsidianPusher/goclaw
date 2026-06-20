import { useState, useEffect, useRef, useId } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import { Bot, ChevronDown } from "lucide-react";
import { useAnchoredDropdownStyle } from "@/hooks/use-anchored-dropdown-style";
import { useHttp } from "@/hooks/use-ws";
import { usePortalDropdownClose } from "@/hooks/use-portal-dropdown-close";
import { useAuthStore } from "@/stores/use-auth-store";
import type { AgentData } from "@/types/agent";

interface AgentSelectorProps {
  value: string;
  onChange: (agentId: string) => void;
}

/** Extract emoji from agent top-level field */
function agentEmoji(agent: AgentData): string | undefined {
  return agent.emoji || undefined;
}

export function AgentSelector({ value, onChange }: AgentSelectorProps) {
  const { t } = useTranslation("common");
  const http = useHttp();
  const connected = useAuthStore((s) => s.connected);
  const [agents, setAgents] = useState<AgentData[]>([]);
  const [open, setOpen] = useState(false);
  const containerRef = useRef<HTMLDivElement>(null);
  const dropdownRef = useRef<HTMLDivElement>(null);
  const listboxId = useId();
  const dropdownStyle = useAnchoredDropdownStyle({
    open,
    triggerRef: containerRef,
    viewportPadding: 8,
    mobileMinWidth: 320,
    maxHeight: 384,
  });

  useEffect(() => {
    if (!connected) return;
    http
      .get<{ agents: AgentData[] }>("/v1/agents")
      .then((res) => {
        const active = (res.agents ?? []).filter((a) => a.status === "active");
        setAgents(active);
      })
      .catch((err) => console.error("[AgentSelector] fetch agents failed:", err));
  }, [http, connected]);

  usePortalDropdownClose({
    open,
    onClose: () => setOpen(false),
    ignore: [containerRef, dropdownRef],
  });

  const selected = agents.find((a) => a.agent_key === value);
  const selectedEmoji = selected ? agentEmoji(selected) : undefined;

  return (
    <div ref={containerRef} className="relative">
      <button
        type="button"
        onClick={() => setOpen(!open)}
        aria-haspopup="listbox"
        aria-expanded={open}
        aria-controls={open ? listboxId : undefined}
        className="flex min-h-11 w-full items-center gap-2 rounded-lg border bg-background px-3.5 py-2.5 text-base transition-colors hover:bg-accent sm:min-h-10 sm:px-3 sm:py-2 sm:text-sm"
      >
        {selectedEmoji ? (
          <span className="text-base shrink-0">{selectedEmoji}</span>
        ) : (
          <Bot className="h-4 w-4 shrink-0 text-muted-foreground" />
        )}
        <span className="flex-1 truncate text-left font-medium">
          {selected?.display_name ?? selected?.agent_key ?? (value || t("selectAgent"))}
        </span>
        <ChevronDown className="h-4 w-4 shrink-0 text-muted-foreground" />
      </button>

      {open && createPortal(
        <div
          ref={dropdownRef}
          id={listboxId}
          role="listbox"
          style={dropdownStyle}
          className="pointer-events-auto max-h-[min(24rem,calc(100dvh-8rem))] overflow-y-auto overscroll-contain rounded-xl border bg-popover p-1.5 shadow-lg"
        >
          {agents.length === 0 && (
            <div className="px-3.5 py-3 text-sm text-muted-foreground">
              {t("noAgentsAvailable")}
            </div>
          )}
          {agents.map((agent) => {
            const emoji = agentEmoji(agent);
            return (
              <button
                key={agent.agent_key}
                type="button"
                onMouseDown={(e) => e.preventDefault()}
                onClick={() => { onChange(agent.agent_key); setOpen(false); }}
                role="option"
                aria-selected={agent.agent_key === value}
                className={`flex min-h-11 w-full items-center gap-2 rounded-lg px-3.5 py-2.5 text-base transition-colors hover:bg-accent sm:min-h-9 sm:px-3 sm:py-2 sm:text-sm ${
                  agent.agent_key === value ? "bg-accent" : ""
                }`}
              >
                {emoji ? (
                  <span className="text-base shrink-0">{emoji}</span>
                ) : (
                  <Bot className="h-4 w-4 shrink-0 text-muted-foreground" />
                )}
                <span className="flex-1 truncate text-left">
                  {agent.display_name || agent.agent_key}
                </span>
                {agent.is_default && (
                  <span className="text-xs text-muted-foreground">{t("default")}</span>
                )}
              </button>
            );
          })}
        </div>,
        document.body,
      )}
    </div>
  );
}
