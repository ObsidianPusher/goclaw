import { useSearchParams } from "react-router";
import { useTranslation } from "react-i18next";
import { Tabs, TabsList, TabsTrigger, TabsContent } from "@/components/ui/tabs";
import { PageHeader } from "@/components/shared/page-header";
import { PageShell } from "@/components/shared/page-shell";
import { ImportExportPage } from "@/pages/import-export/import-export-page";
import { BackupRestorePage } from "@/pages/backup-restore/backup-restore-page";

export function OperationsPage() {
  const { t } = useTranslation("sidebar");
  const [params, setParams] = useSearchParams();
  const tab = params.get("tab") ?? "import-export";

  const setTab = (value: string) => {
    const next = new URLSearchParams(params);
    next.set("tab", value);
    setParams(next, { replace: true });
  };

  return (
    <PageShell contentClassName="space-y-6">
      <PageHeader
        title={t("nav.operations", "运维")}
        description={t("nav.operationsDesc", "集中管理导入导出、备份与恢复等低频运维能力。")}
      />

      <Tabs value={tab} onValueChange={setTab}>
        <TabsList>
          <TabsTrigger value="import-export">{t("nav.importExport")}</TabsTrigger>
          <TabsTrigger value="backup-restore">{t("nav.backupRestore")}</TabsTrigger>
        </TabsList>

        <TabsContent value="import-export" className="mt-4">
          <ImportExportPage embedded />
        </TabsContent>
        <TabsContent value="backup-restore" className="mt-4">
          <BackupRestorePage embedded />
        </TabsContent>
      </Tabs>
    </PageShell>
  );
}
