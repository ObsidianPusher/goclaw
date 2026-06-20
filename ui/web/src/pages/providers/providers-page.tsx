import { Suspense, lazy, useEffect, useMemo, useState } from "react";
import { useNavigate, useParams } from "react-router";
import { useTranslation } from "react-i18next";
import { Cpu, Plus } from "lucide-react";
import { Button } from "@/components/ui/button";
import { PageHeader } from "@/components/shared/page-header";
import { PageShell } from "@/components/shared/page-shell";
import { EmptyState } from "@/components/shared/empty-state";
import { SearchInput } from "@/components/shared/search-input";
import { Pagination } from "@/components/shared/pagination";
import { TableSkeleton } from "@/components/shared/loading-skeleton";
import { ConfirmDeleteDialog } from "@/components/shared/confirm-delete-dialog";
import { useDeferredLoading } from "@/hooks/use-deferred-loading";
import { usePagination } from "@/hooks/use-pagination";
import { ProviderDetailPage } from "./provider-detail/provider-detail-page";
import { useProviders, type ProviderData } from "./hooks/use-providers";
import { ProviderListRow } from "./provider-list-row";

const ProviderFormDialog = lazy(() =>
  import("./provider-form-dialog").then((module) => ({ default: module.ProviderFormDialog })),
);

export function ProvidersPage() {
  const { id: detailId } = useParams<{ id: string }>();
  const navigate = useNavigate();

  if (detailId) {
    return <ProviderDetailPage providerId={detailId} onBack={() => navigate("/providers")} />;
  }

  return <ProviderListView />;
}

function ProviderListView() {
  const { t } = useTranslation("providers");
  const navigate = useNavigate();
  const { providers, loading, refresh, createProvider, deleteProvider } = useProviders();
  const showSkeleton = useDeferredLoading(loading && providers.length === 0);

  const [search, setSearch] = useState("");
  const [formOpen, setFormOpen] = useState(false);
  const [deleteTarget, setDeleteTarget] = useState<ProviderData | null>(null);
  const [deleteLoading, setDeleteLoading] = useState(false);
  const searchLower = search.trim().toLowerCase();

  const filtered = useMemo(
    () =>
      providers.filter((provider) =>
        [provider.name, provider.display_name || "", provider.provider_type]
          .some((value) => value.toLowerCase().includes(searchLower)),
      ),
    [providers, searchLower],
  );
  const { pageItems, pagination, setPage, setPageSize, resetPage } = usePagination(filtered);

  useEffect(() => {
    resetPage();
  }, [search, resetPage]);

  const handleDelete = async () => {
    if (!deleteTarget) return;
    setDeleteLoading(true);
    try {
      await deleteProvider(deleteTarget.id);
      setDeleteTarget(null);
    } finally {
      setDeleteLoading(false);
    }
  };

  return (
    <PageShell contentClassName="space-y-4">
      <PageHeader
        title={t("title")}
        description={t("description")}
        actions={(
          <Button onClick={() => setFormOpen(true)} className="gap-1">
            <Plus className="h-4 w-4" /> {t("addProvider")}
          </Button>
        )}
      />

      <div className="mt-4 flex flex-wrap items-center gap-2">
        <SearchInput
          value={search}
          onChange={setSearch}
          placeholder={t("searchPlaceholder")}
          className="max-w-sm"
        />
      </div>

      <div className="mt-6">
        {showSkeleton ? (
          <TableSkeleton />
        ) : filtered.length === 0 ? (
          <EmptyState
            icon={Cpu}
            title={search ? t("noMatchTitle") : t("emptyTitle")}
            description={search ? t("noMatchDescription") : t("emptyDescription")}
          />
        ) : (
          <>
            <div className="mt-4 flex flex-col gap-2">
              {pageItems.map((provider) => (
                <ProviderListRow
                  key={provider.id}
                  provider={provider}
                  onClick={() => navigate(`/providers/${provider.id}`)}
                  onDelete={() => setDeleteTarget(provider)}
                />
              ))}
            </div>
            <div className="mt-4">
              <Pagination
                page={pagination.page}
                pageSize={pagination.pageSize}
                total={pagination.total}
                totalPages={pagination.totalPages}
                onPageChange={setPage}
                onPageSizeChange={setPageSize}
              />
            </div>
          </>
        )}
      </div>

      <Suspense fallback={null}>
        <ProviderFormDialog
          open={formOpen}
          onOpenChange={setFormOpen}
          onSubmit={async (data) => {
            await createProvider(data);
            refresh();
          }}
          existingProviders={providers}
        />
      </Suspense>

      <ConfirmDeleteDialog
        open={!!deleteTarget}
        onOpenChange={(open) => !open && setDeleteTarget(null)}
        title={t("delete.title")}
        description={t("delete.description", { name: deleteTarget?.display_name || deleteTarget?.name })}
        confirmValue={deleteTarget?.display_name || deleteTarget?.name || ""}
        confirmLabel={t("delete.confirmLabel")}
        onConfirm={handleDelete}
        loading={deleteLoading}
      />
    </PageShell>
  );
}
