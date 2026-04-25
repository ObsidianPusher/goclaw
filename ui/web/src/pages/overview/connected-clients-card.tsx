import { useMemo } from "react";
import { Users } from "lucide-react";
import { useTranslation } from "react-i18next";
import { Badge } from "@/components/ui/badge";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import type { ClientInfo } from "./types";
import { formatClientTime } from "./hooks/use-live-uptime";
import { useContactResolver } from "@/hooks/use-contact-resolver";
import { formatUserLabel } from "@/lib/format-user-label";

export function ConnectedClientsCard({
  clients,
  currentId,
}: {
  clients: ClientInfo[];
  currentId?: string;
}) {
  const { t } = useTranslation("overview");
  const userIds = useMemo(() => clients.map((c) => c.userId).filter(Boolean) as string[], [clients]);
  const { resolve } = useContactResolver(userIds);
  return (
    <Card className="rounded-2xl shadow-sm shadow-black/5">
      <CardHeader className="pb-3">
        <CardTitle className="text-base flex items-center gap-2">
          <Users className="h-4 w-4" /> {t("connectedClients.title")}
          {clients.length > 0 && (
            <Badge variant="secondary" className="ml-1">
              {clients.length}
            </Badge>
          )}
        </CardTitle>
      </CardHeader>
      <CardContent>
        {clients.length === 0 ? (
          <p className="py-6 text-center text-sm text-muted-foreground">
            {t("connectedClients.noClients")}
          </p>
        ) : (
          <>
            <div className="hidden overflow-x-auto md:block">
              <table className="w-full text-sm">
                <thead>
                  <tr className="border-b text-left text-muted-foreground">
                    <th className="pb-2 pr-3 font-medium">{t("connectedClients.columns.ip")}</th>
                    <th className="pb-2 px-3 font-medium">{t("connectedClients.columns.user")}</th>
                    <th className="pb-2 px-3 font-medium">{t("connectedClients.columns.role")}</th>
                    <th className="pb-2 pl-3 font-medium">{t("connectedClients.columns.connected")}</th>
                  </tr>
                </thead>
                <tbody>
                  {clients.map((c) => {
                    const isYou = c.id === currentId;
                    return (
                      <tr
                        key={c.id}
                        className={`border-b last:border-0 ${isYou ? "bg-muted/50" : ""}`}
                      >
                        <td className="py-2 pr-3 font-mono text-xs">
                          {c.remoteAddr}
                          {isYou && (
                            <Badge
                              variant="info"
                              className="ml-1.5 text-2xs px-1 py-0"
                            >
                              {t("connectedClients.you")}
                            </Badge>
                          )}
                        </td>
                        <td className="py-2 px-3 font-mono text-xs">
                          {c.userId ? formatUserLabel(c.userId, resolve) : "--"}
                        </td>
                        <td className="py-2 px-3">
                          <Badge
                            variant={
                              c.role === "admin" || c.role === "owner"
                                ? "default"
                                : c.role === "operator"
                                  ? "secondary"
                                  : "outline"
                            }
                            className="text-2xs"
                          >
                            {c.role}
                          </Badge>
                        </td>
                        <td className="py-2 pl-3 text-xs text-muted-foreground whitespace-nowrap">
                          {formatClientTime(c.connectedAt)}
                        </td>
                      </tr>
                    );
                  })}
                </tbody>
              </table>
            </div>
            <div className="space-y-3 md:hidden">
              {clients.map((c) => {
                const isYou = c.id === currentId;
                return (
                  <div key={c.id} className={`rounded-xl border p-3 ${isYou ? "bg-muted/40" : "bg-muted/10"}`}>
                    <div className="flex items-start justify-between gap-3">
                      <div className="min-w-0">
                        <p className="break-anywhere font-mono text-xs">{c.remoteAddr}</p>
                        <p className="mt-1 break-anywhere font-mono text-xs text-muted-foreground">
                          {c.userId ? formatUserLabel(c.userId, resolve) : "--"}
                        </p>
                      </div>
                      <div className="flex flex-col items-end gap-1">
                        {isYou && (
                          <Badge variant="info" className="text-2xs px-1.5 py-0.5">
                            {t("connectedClients.you")}
                          </Badge>
                        )}
                        <Badge
                          variant={
                            c.role === "admin" || c.role === "owner"
                              ? "default"
                              : c.role === "operator"
                                ? "secondary"
                                : "outline"
                          }
                          className="text-2xs"
                        >
                          {c.role}
                        </Badge>
                      </div>
                    </div>
                    <p className="mt-3 text-xs text-muted-foreground">
                      {formatClientTime(c.connectedAt)}
                    </p>
                  </div>
                );
              })}
            </div>
          </>
        )}
      </CardContent>
    </Card>
  );
}
