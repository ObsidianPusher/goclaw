import { useState, useEffect, useCallback } from "react";
import { useHttp } from "@/hooks/use-ws";
import { useWsEvent } from "@/hooks/use-ws-event";
import { Events } from "@/api/protocol";
import type { SessionInfo } from "@/types/session";
import { useAuthStore } from "@/stores/use-auth-store";
import { toast } from "@/stores/use-toast-store";
import i18next from "i18next";
import { userFriendlyError } from "@/lib/error-utils";
import { uniqueId } from "@/lib/utils";
import { useRequestGuard } from "@/hooks/use-request-guard";
import { sortSessionsByPinnedAndUpdated } from "../../../../../shared/src/session-listing";

/**
 * Manages the session list for the chat sidebar.
 * Loads sessions for the selected agent, supports creating new sessions.
 */
export function useChatSessions(agentId: string) {
  const http = useHttp();
  const connected = useAuthStore((s) => s.connected);
  const [sessions, setSessions] = useState<SessionInfo[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const loadGuard = useRequestGuard();
  const { begin: beginLoad, isCurrent: isCurrentLoad } = loadGuard;

  const loadSessions = useCallback(async () => {
    if (!connected) return;
    const requestId = beginLoad();
    setLoading(true);
    setError(null);
    try {
      const res = await http.get<{ sessions: SessionInfo[] }>(
        "/v1/sessions",
        { agentId, channel: "ws" },
      );
      if (!isCurrentLoad(requestId)) return;
      setSessions(sortSessionsByPinnedAndUpdated(res.sessions ?? []));
    } catch (err) {
      if (!isCurrentLoad(requestId)) return;
      setError(err instanceof Error ? err.message : "Failed to load sessions");
    } finally {
      if (isCurrentLoad(requestId)) {
        setLoading(false);
      }
    }
  }, [agentId, beginLoad, connected, http, isCurrentLoad]);

  useEffect(() => {
    loadSessions();
  }, [loadSessions]);

  const buildNewSessionKey = useCallback(() => {
    const convId = uniqueId();
    return `agent:${agentId}:ws:direct:${convId}`;
  }, [agentId]);

  const deleteSession = useCallback(async (key: string) => {
    if (!connected) return;
    try {
      await http.delete(`/v1/sessions/${encodeURIComponent(key)}`);
      await loadSessions();
      toast.success(i18next.t("sessions:toast.deleted"));
    } catch (err) {
      toast.error(i18next.t("sessions:toast.deleteFailed"), userFriendlyError(err));
      throw err;
    }
  }, [http, connected, loadSessions]);

  const patchSession = useCallback(
    async (key: string, updates: { label?: string; model?: string; metadata?: Record<string, string> }) => {
      if (!connected) return;
      try {
        await http.patch(`/v1/sessions/${encodeURIComponent(key)}`, updates);
        await loadSessions();
        toast.success(i18next.t("sessions:toast.updated"));
      } catch (err) {
        toast.error(i18next.t("sessions:toast.updateFailed"), userFriendlyError(err));
        throw err;
      }
    },
    [http, connected, loadSessions],
  );

  const setPinned = useCallback(async (key: string, pinned: boolean) => {
    await patchSession(key, {
      metadata: pinned ? { pinned: "1" } : { pinned: "" },
    });
  }, [patchSession]);

  // Update session label in-place when backend generates a title.
  const handleSessionUpdated = useCallback((payload: unknown) => {
    const event = payload as { sessionKey?: string; label?: string };
    if (!event?.sessionKey || !event?.label) return;
    setSessions((prev) =>
      prev.map((s) =>
        s.key === event.sessionKey ? { ...s, label: event.label } : s,
      ),
    );
  }, []);
  useWsEvent(Events.SESSION_UPDATED, handleSessionUpdated);

  return {
    sessions,
    loading,
    error,
    refresh: loadSessions,
    buildNewSessionKey,
    deleteSession,
    patchSession,
    setPinned,
  };
}
