import { useMemo, useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { Plus, RefreshCw, Users, Shield, UserRound, Ban } from "lucide-react";
import { useHttp } from "@/hooks/use-ws";
import { queryKeys } from "@/lib/query-keys";
import { PageShell } from "@/components/shared/page-shell";
import { PageHeader } from "@/components/shared/page-header";
import { EmptyState } from "@/components/shared/empty-state";
import { TableSkeleton } from "@/components/shared/loading-skeleton";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Badge } from "@/components/ui/badge";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { ConfirmDeleteDialog } from "@/components/shared/confirm-delete-dialog";
import { toast } from "@/stores/use-toast-store";

type UserData = {
  id: string;
  user_id: string;
  display_name?: string | null;
  email?: string | null;
  status: string;
  created_at: string;
  updated_at: string;
};

export function UsersPage() {
  const { t } = useTranslation("users");
  const { t: tc } = useTranslation("common");
  const http = useHttp();
  const queryClient = useQueryClient();
  const [search, setSearch] = useState("");
  const [createOpen, setCreateOpen] = useState(false);
  const [deleteTarget, setDeleteTarget] = useState<UserData | null>(null);
  const [creating, setCreating] = useState(false);
  const [deleting, setDeleting] = useState(false);
  const [form, setForm] = useState({ user_id: "", display_name: "", email: "" });

  const { data, isLoading, isFetching } = useQuery({
    queryKey: queryKeys.users.list({ q: search }),
    queryFn: async () => {
      const res = await http.get<{ users: UserData[] }>("/v1/users", { q: search, limit: "100" });
      return res.users ?? [];
    },
  });

  const users = data ?? [];
  const spinning = isFetching && !isLoading;

  const statusBadge = useMemo(
    () => (status: string) => (status === "active" ? "default" : "secondary"),
    [],
  );

  const refresh = async () => {
    await queryClient.invalidateQueries({ queryKey: queryKeys.users.all });
  };

  const handleCreate = async () => {
    if (!form.user_id.trim()) return;
    setCreating(true);
    try {
      await http.post("/v1/users", {
        user_id: form.user_id.trim(),
        display_name: form.display_name.trim() || undefined,
        email: form.email.trim() || undefined,
        status: "active",
      });
      setCreateOpen(false);
      setForm({ user_id: "", display_name: "", email: "" });
      await refresh();
      toast.success(t("createUser"), form.user_id);
    } catch (err) {
      toast.error(t("createUser"), err instanceof Error ? err.message : "");
    } finally {
      setCreating(false);
    }
  };

  const handleDelete = async () => {
    if (!deleteTarget) return;
    setDeleting(true);
    try {
      await http.delete(`/v1/users/${deleteTarget.id}`);
      setDeleteTarget(null);
      await refresh();
      toast.success(t("deleteUser"), deleteTarget.user_id);
    } catch (err) {
      toast.error(t("deleteUser"), err instanceof Error ? err.message : "");
    } finally {
      setDeleting(false);
    }
  };

  return (
    <PageShell contentClassName="space-y-4">
      <PageHeader
        title={t("title")}
        description={t("description")}
        actions={
          <div className="flex gap-2">
            <Button size="sm" onClick={() => setCreateOpen(true)} className="gap-1">
              <Plus className="h-3.5 w-3.5" /> {t("createUser")}
            </Button>
            <Button variant="outline" size="sm" onClick={refresh} disabled={spinning} className="gap-1">
              <RefreshCw className={spinning ? "h-3.5 w-3.5 animate-spin" : "h-3.5 w-3.5"} />
              {tc("refresh")}
            </Button>
          </div>
        }
      />

      <div className="flex max-w-md items-center gap-2">
        <Input value={search} onChange={(e) => setSearch(e.target.value)} placeholder={t("searchPlaceholder")} />
      </div>

      {isLoading && users.length === 0 ? (
        <TableSkeleton rows={5} />
      ) : users.length === 0 ? (
        <EmptyState icon={Users} title={t("noUsers")} description={t("description")} />
      ) : (
        <div className="overflow-hidden rounded-lg border">
          <div className="overflow-x-auto">
            <table className="w-full min-w-[760px] text-sm">
              <thead className="bg-muted/50">
                <tr className="border-b text-left">
                  <th className="px-4 py-3">{t("userId")}</th>
                  <th className="px-4 py-3">{t("displayName")}</th>
                  <th className="px-4 py-3">{t("email")}</th>
                  <th className="px-4 py-3">{t("status")}</th>
                  <th className="px-4 py-3">{t("created")}</th>
                  <th className="px-4 py-3 text-right">{tc("actions")}</th>
                </tr>
              </thead>
              <tbody>
                {users.map((u) => (
                  <tr key={u.id} className="border-b last:border-0 hover:bg-muted/30">
                    <td className="px-4 py-3 font-mono text-xs">{u.user_id}</td>
                    <td className="px-4 py-3">{u.display_name || "-"}</td>
                    <td className="px-4 py-3">{u.email || "-"}</td>
                    <td className="px-4 py-3">
                      <Badge variant={statusBadge(u.status)}>
                        {u.status === "active" ? <Shield className="mr-1 h-3 w-3" /> : <Ban className="mr-1 h-3 w-3" />}
                        {u.status}
                      </Badge>
                    </td>
                    <td className="px-4 py-3 text-muted-foreground">{new Date(u.created_at).toLocaleDateString()}</td>
                    <td className="px-4 py-3 text-right">
                      <Button variant="ghost" size="sm" onClick={() => setDeleteTarget(u)} className="gap-1 text-destructive">
                        <UserRound className="h-3.5 w-3.5" /> {t("deleteUser")}
                      </Button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>
      )}

      <Dialog open={createOpen} onOpenChange={setCreateOpen}>
        <DialogContent className="sm:max-w-md">
          <DialogHeader>
            <DialogTitle>{t("createUser")}</DialogTitle>
            <DialogDescription>{t("createDescription")}</DialogDescription>
          </DialogHeader>
          <div className="space-y-4 py-2">
            <div className="space-y-1.5">
              <Label>{t("userId")}</Label>
              <Input value={form.user_id} onChange={(e) => setForm((f) => ({ ...f, user_id: e.target.value }))} placeholder="user-123" />
            </div>
            <div className="space-y-1.5">
              <Label>{t("displayName")}</Label>
              <Input value={form.display_name} onChange={(e) => setForm((f) => ({ ...f, display_name: e.target.value }))} placeholder="Alice" />
            </div>
            <div className="space-y-1.5">
              <Label>{t("email")}</Label>
              <Input value={form.email} onChange={(e) => setForm((f) => ({ ...f, email: e.target.value }))} placeholder="alice@example.com" />
            </div>
          </div>
          <DialogFooter>
            <Button variant="outline" onClick={() => setCreateOpen(false)} disabled={creating}>{tc("cancel")}</Button>
            <Button onClick={handleCreate} disabled={creating || !form.user_id.trim()}>{t("createUser")}</Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      {deleteTarget && (
        <ConfirmDeleteDialog
          open={!!deleteTarget}
          onOpenChange={(open) => !open && setDeleteTarget(null)}
          title={t("deleteUser")}
          description={t("deleteConfirm")}
          confirmValue={deleteTarget.user_id}
          confirmLabel={t("deleteUser")}
          onConfirm={handleDelete}
          loading={deleting}
        />
      )}
    </PageShell>
  );
}
