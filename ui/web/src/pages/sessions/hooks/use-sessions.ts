import { useCallback } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useHttp } from "@/hooks/use-ws";
import { useAuthStore } from "@/stores/use-auth-store";
import { queryKeys } from "@/lib/query-keys";
import type { SessionInfo, SessionPreview, Message } from "@/types/session";
import { toast } from "@/stores/use-toast-store";
import i18next from "i18next";
import { userFriendlyError } from "@/lib/error-utils";

interface UseSessionsOptions {
  agentFilter?: string;
  limit?: number;
  offset?: number;
}

export function useSessions(opts: UseSessionsOptions = {}) {
  const http = useHttp();
  const connected = useAuthStore((s) => s.connected);
  const queryClient = useQueryClient();
  const { agentFilter, limit, offset } = opts;

  const queryKey = queryKeys.sessions.list({ agentFilter, limit, offset });

  const { data, isPending: loading } = useQuery({
    queryKey,
    queryFn: async () => {
      const res = await http.get<{ sessions: SessionInfo[]; total?: number }>("/v1/sessions", {
        ...(agentFilter ? { agentId: agentFilter } : {}),
        ...(limit ? { limit: String(limit) } : {}),
        ...(offset ? { offset: String(offset) } : {}),
      });
      return { sessions: res.sessions ?? [], total: res.total ?? 0 };
    },
    placeholderData: (prev) => prev,
    staleTime: 60_000,
    enabled: connected,
  });

  const sessions = data?.sessions ?? [];
  const total = data?.total ?? 0;

  const invalidate = useCallback(
    () => queryClient.invalidateQueries({ queryKey: queryKeys.sessions.all }),
    [queryClient],
  );

  const preview = useCallback(
    async (key: string): Promise<SessionPreview | null> => {
      const res = await http.get<{ key: string; messages: Message[]; summary?: string; usage?: SessionPreview["usage"] }>(
        `/v1/sessions/${encodeURIComponent(key)}`,
      );
      return { key: res.key, messages: res.messages ?? [], summary: res.summary };
    },
    [http],
  );

  const deleteSession = useCallback(
    async (key: string) => {
      try {
        await http.delete(`/v1/sessions/${encodeURIComponent(key)}`);
        await invalidate();
        toast.success(i18next.t("sessions:toast.deleted"));
      } catch (err) {
        toast.error(i18next.t("sessions:toast.deleteFailed"), userFriendlyError(err));
        throw err;
      }
    },
    [http, invalidate],
  );

  const resetSession = useCallback(
    async (key: string) => {
      try {
        await http.post(`/v1/sessions/${encodeURIComponent(key)}/reset`, {});
        await invalidate();
        toast.success(i18next.t("sessions:toast.reset"));
      } catch (err) {
        toast.error(i18next.t("sessions:toast.resetFailed"), userFriendlyError(err));
        throw err;
      }
    },
    [http, invalidate],
  );

  const patchSession = useCallback(
    async (key: string, updates: { label?: string; model?: string; metadata?: Record<string, string> }) => {
      try {
        await http.patch(`/v1/sessions/${encodeURIComponent(key)}`, updates);
        await invalidate();
        toast.success(i18next.t("sessions:toast.updated"));
      } catch (err) {
        toast.error(i18next.t("sessions:toast.updateFailed"), userFriendlyError(err));
        throw err;
      }
    },
    [http, invalidate],
  );

  return { sessions, total, loading, refresh: invalidate, preview, deleteSession, resetSession, patchSession };
}
