import { useMemo } from "react";
import { ArrowRight } from "lucide-react";
import { Link } from "react-router";
import { useTranslation } from "react-i18next";
import { StatusBadge } from "@/components/shared/status-badge";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { ROUTES } from "@/lib/constants";
import {
  formatRelativeTime,
  formatTokens,
  formatDuration,
} from "@/lib/format";
import { useContactResolver } from "@/hooks/use-contact-resolver";
import { formatUserLabel } from "@/lib/format-user-label";

interface Trace {
  id: string;
  name: string;
  user_id: string;
  channel: string;
  total_input_tokens: number;
  total_output_tokens: number;
  duration_ms: number;
  status: string;
  created_at: string;
}

export function RecentRequestsCard({ traces }: { traces: Trace[] }) {
  const { t } = useTranslation("overview");
  const userIds = useMemo(() => traces.map((tr) => tr.user_id).filter(Boolean) as string[], [traces]);
  const { resolve } = useContactResolver(userIds);
  return (
    <Card className="rounded-2xl shadow-sm shadow-black/5">
      <CardHeader className="flex flex-col gap-2 pb-3 sm:flex-row sm:items-center sm:justify-between">
        <CardTitle className="text-base">{t("recentRequests.title")}</CardTitle>
        {traces.length > 0 && (
          <Link
            to={ROUTES.TRACES}
            className="flex items-center gap-1 text-xs text-muted-foreground hover:text-foreground transition-colors"
          >
            {t("recentRequests.viewAll")} <ArrowRight className="h-3 w-3" />
          </Link>
        )}
      </CardHeader>
      <CardContent>
        {traces.length === 0 ? (
          <p className="py-6 text-center text-sm text-muted-foreground">
            {t("recentRequests.noRequests")}
          </p>
        ) : (
          <>
            <div className="hidden overflow-x-auto md:block">
              <table className="w-full text-sm">
                <thead>
                  <tr className="border-b text-left text-muted-foreground">
                    <th className="pb-2 pr-4 font-medium">{t("recentRequests.columns.time")}</th>
                    <th className="pb-2 px-4 font-medium">{t("recentRequests.columns.name")}</th>
                    <th className="pb-2 px-4 font-medium">{t("recentRequests.columns.user")}</th>
                    <th className="pb-2 px-4 font-medium">{t("recentRequests.columns.channel")}</th>
                    <th className="pb-2 px-4 font-medium text-right">{t("recentRequests.columns.tokens")}</th>
                    <th className="pb-2 px-4 font-medium text-right">
                      {t("recentRequests.columns.duration")}
                    </th>
                    <th className="pb-2 pl-4 font-medium">{t("recentRequests.columns.status")}</th>
                  </tr>
                </thead>
                <tbody>
                  {traces.map((t) => (
                    <tr key={t.id} className="border-b last:border-0">
                      <td className="py-2.5 pr-4 text-muted-foreground whitespace-nowrap">
                        {formatRelativeTime(t.created_at)}
                      </td>
                      <td className="py-2.5 px-4 max-w-[160px] truncate">
                        {t.name || "--"}
                      </td>
                      <td className="py-2.5 px-4 font-mono text-xs">
                        {t.user_id ? formatUserLabel(t.user_id, resolve) : "--"}
                      </td>
                      <td className="py-2.5 px-4">{t.channel || "--"}</td>
                      <td className="py-2.5 px-4 text-right tabular-nums">
                        {formatTokens(t.total_input_tokens + t.total_output_tokens)}
                      </td>
                      <td className="py-2.5 px-4 text-right tabular-nums">
                        {formatDuration(t.duration_ms)}
                      </td>
                      <td className="py-2.5 pl-4">
                        <StatusBadge
                          status={
                            t.status === "completed"
                              ? "success"
                              : t.status === "error"
                                ? "error"
                                : t.status === "running"
                                  ? "info"
                                  : "default"
                          }
                          label={t.status}
                        />
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
            <div className="space-y-3 md:hidden">
              {traces.map((trace) => (
                <div key={trace.id} className="rounded-xl border bg-muted/20 p-3">
                  <div className="flex items-start justify-between gap-3">
                    <div className="min-w-0">
                      <p className="truncate text-sm font-medium">{trace.name || "--"}</p>
                      <p className="mt-1 text-xs text-muted-foreground">
                        {formatRelativeTime(trace.created_at)}
                      </p>
                    </div>
                    <StatusBadge
                      status={
                        trace.status === "completed"
                          ? "success"
                          : trace.status === "error"
                            ? "error"
                            : trace.status === "running"
                              ? "info"
                              : "default"
                      }
                      label={trace.status}
                    />
                  </div>
                  <div className="mt-3 grid grid-cols-2 gap-2 text-xs">
                    <div>
                      <p className="text-muted-foreground">{t("recentRequests.columns.user")}</p>
                      <p className="break-anywhere font-mono">{trace.user_id ? formatUserLabel(trace.user_id, resolve) : "--"}</p>
                    </div>
                    <div>
                      <p className="text-muted-foreground">{t("recentRequests.columns.channel")}</p>
                      <p className="break-anywhere">{trace.channel || "--"}</p>
                    </div>
                    <div>
                      <p className="text-muted-foreground">{t("recentRequests.columns.tokens")}</p>
                      <p className="tabular-nums">{formatTokens(trace.total_input_tokens + trace.total_output_tokens)}</p>
                    </div>
                    <div>
                      <p className="text-muted-foreground">{t("recentRequests.columns.duration")}</p>
                      <p className="tabular-nums">{formatDuration(trace.duration_ms)}</p>
                    </div>
                  </div>
                </div>
              ))}
            </div>
          </>
        )}
      </CardContent>
    </Card>
  );
}
