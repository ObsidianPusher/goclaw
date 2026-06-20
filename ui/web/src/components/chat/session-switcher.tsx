import { memo, useMemo, useState } from "react";
import { useTranslation } from "react-i18next";
import { MessageSquare, Pencil, Pin, PinOff, Trash2 } from "lucide-react";
import { formatRelativeTime } from "@/lib/format";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Button } from "@/components/ui/button";
import type { SessionInfo } from "@/types/session";
import { SessionRenameDialog } from "@/pages/sessions/session-rename-dialog";
import {
  getSessionGroups,
  getSessionDisplayTitle,
  isSessionPinned,
} from "../../../../shared/src/session-listing";

interface SessionSwitcherProps {
  sessions: SessionInfo[];
  activeKey: string;
  onSelect: (key: string) => void;
  onDelete?: (key: string) => void;
  onRename?: (key: string, updates: { label?: string }) => Promise<void> | void;
  onTogglePin?: (key: string, pinned: boolean) => Promise<void> | void;
  disabled?: boolean;
  isSessionLocked?: (session: SessionInfo) => boolean;
  loading?: boolean;
}

/** Build a human-friendly label from session metadata or key */
function sessionLabel(session: SessionInfo): string {
  const fallback = session.key;
  return getSessionDisplayTitle(session, fallback);
}

export const SessionSwitcher = memo(function SessionSwitcher({ sessions, activeKey, onSelect, onDelete, onRename, onTogglePin, disabled, isSessionLocked, loading }: SessionSwitcherProps) {
  const { t } = useTranslation("chat");
  const { t: ts } = useTranslation("sessions");
  const { t: tc } = useTranslation("common");
  const [deleteTarget, setDeleteTarget] = useState<SessionInfo | null>(null);
  const [renameTarget, setRenameTarget] = useState<SessionInfo | null>(null);
  const groups = useMemo(
    () => getSessionGroups(sessions, {
      pinned: ts("groups.pinned"),
      today: ts("groups.today"),
      yesterday: ts("groups.yesterday"),
      last7Days: ts("groups.last7Days"),
      last30Days: ts("groups.last30Days"),
      older: ts("groups.older"),
    }),
    [sessions, ts],
  );

  if (sessions.length === 0 && loading) {
    return (
      <div className="space-y-2 p-2">
        {Array.from({ length: 3 }).map((_, i) => (
          <div key={i} className="h-12 animate-pulse rounded-lg bg-muted" />
        ))}
      </div>
    );
  }

  if (sessions.length === 0) {
    return (
      <div className="px-4 py-8 text-center text-sm text-muted-foreground">
        {tc("noSessions")}
      </div>
    );
  }

  return (
    <>
      <div className="space-y-3 p-2">
        {groups.map((group) => (
          <div key={group.key} className="space-y-1.5">
            <div className="px-1 text-[10px] font-semibold uppercase tracking-[0.18em] text-muted-foreground">
              {group.label}
            </div>
            <div className="space-y-1">
              {group.items.map((session) => {
                const isActive = session.key === activeKey;
                const label = sessionLabel(session);
                const isLocked = !!isSessionLocked?.(session);
                const itemDisabled = !!disabled;
                const mutationDisabled = !!disabled || isLocked;
                const pinned = isSessionPinned(session);

                return (
                  <div
                    key={session.key}
                    className={`group flex items-stretch gap-1.5 rounded-2xl border px-2 py-2 transition-colors ${
                      itemDisabled
                        ? "cursor-not-allowed opacity-60"
                        : isActive
                          ? "border-accent/40 bg-accent/8 shadow-sm"
                          : "border-transparent bg-background/40 hover:bg-muted/70"
                    }`}
                  >
                    <button
                      type="button"
                      onClick={() => { if (!itemDisabled) onSelect(session.key); }}
                      disabled={itemDisabled}
                      aria-disabled={itemDisabled}
                      className="flex min-w-0 flex-1 items-center gap-2 rounded-xl text-left"
                    >
                      <MessageSquare className={`h-4 w-4 shrink-0 ${isActive ? "text-accent" : "text-muted-foreground"}${isLocked ? " opacity-70" : ""}`} />
                      <div className="min-w-0 flex-1">
                        <div className="flex items-center gap-1.5">
                          <div className="truncate font-medium text-[13px]">{label}</div>
                          {pinned && <span className="rounded-full bg-amber-500/15 px-1.5 py-0.5 text-[10px] font-medium text-amber-700">{group.label}</span>}
                        </div>
                        <div className="flex flex-wrap items-center gap-x-1.5 gap-y-0.5 text-xs-plus text-muted-foreground">
                          <span>{session.messageCount} {tc("messages")}</span>
                          <span>·</span>
                          <span>{formatRelativeTime(session.updated)}</span>
                          {isLocked && (
                            <>
                              <span>·</span>
                              <span>{t("status.busy", { defaultValue: "运行中" })}</span>
                            </>
                          )}
                        </div>
                      </div>
                    </button>
                    {(onTogglePin || onRename || onDelete) && (
                      <div className="flex shrink-0 items-center gap-0.5">
                        {onTogglePin && (
                          <button
                            type="button"
                            disabled={mutationDisabled}
                            onClick={(e) => {
                              e.stopPropagation();
                              if (mutationDisabled) return;
                              void onTogglePin(session.key, !pinned);
                            }}
                            className="rounded-md p-1.5 text-muted-foreground transition-colors hover:bg-amber-500/10 hover:text-amber-600 disabled:cursor-not-allowed disabled:opacity-40"
                            title={pinned ? ts("menu.unpin") : ts("menu.pin")}
                            aria-label={pinned ? ts("menu.unpin") : ts("menu.pin")}
                          >
                            {pinned ? <PinOff className="h-3.5 w-3.5" /> : <Pin className="h-3.5 w-3.5" />}
                          </button>
                        )}
                        {onRename && (
                          <button
                            type="button"
                            disabled={mutationDisabled}
                            onClick={(e) => {
                              e.stopPropagation();
                              if (mutationDisabled) return;
                              setRenameTarget(session);
                            }}
                            className="rounded-md p-1.5 text-muted-foreground transition-colors hover:bg-accent hover:text-accent-foreground disabled:cursor-not-allowed disabled:opacity-40"
                            title={t("renameChat")}
                            aria-label={t("renameChat")}
                          >
                            <Pencil className="h-3.5 w-3.5" />
                          </button>
                        )}
                        {onDelete && (
                          <button
                            type="button"
                            disabled={mutationDisabled}
                            onClick={(e) => {
                              e.stopPropagation();
                              if (mutationDisabled) return;
                              setDeleteTarget(session);
                            }}
                            className="rounded-md p-1.5 text-muted-foreground transition-colors hover:bg-destructive/10 hover:text-destructive disabled:cursor-not-allowed disabled:opacity-40"
                            title={t("deleteChat")}
                            aria-label={t("deleteChat")}
                          >
                            <Trash2 className="h-3.5 w-3.5" />
                          </button>
                        )}
                      </div>
                    )}
                  </div>
                );
              })}
            </div>
          </div>
        ))}
      </div>

      <Dialog open={!!deleteTarget} onOpenChange={(open) => !open && setDeleteTarget(null)}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{t("deleteChat")}</DialogTitle>
            <DialogDescription>
              {t("deleteChatConfirm")}
              {deleteTarget ? ` ${sessionLabel(deleteTarget)}.` : ""}
            </DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button variant="outline" onClick={() => setDeleteTarget(null)}>{tc("cancel")}</Button>
            <Button
              variant="destructive"
              onClick={() => {
                if (deleteTarget) {
                  onDelete?.(deleteTarget.key);
                  setDeleteTarget(null);
                }
              }}
            >
              {tc("delete")}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <SessionRenameDialog
        open={!!renameTarget}
        initialValue={renameTarget ? sessionLabel(renameTarget) : ""}
        onOpenChange={(open) => {
          if (!open) setRenameTarget(null);
        }}
        onConfirm={async (label) => {
          if (renameTarget && onRename) {
            await onRename(renameTarget.key, { label });
            setRenameTarget(null);
          }
        }}
      />
    </>
  );
});
