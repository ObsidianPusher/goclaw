import { useTranslation } from "react-i18next";
import { PageHeader } from "@/components/shared/page-header";
import { PageShell } from "@/components/shared/page-shell";
import { SystemBackupPanel } from "./system-backup-panel";
import { SystemRestorePanel } from "./system-restore-panel";

interface BackupRestorePageProps {
  embedded?: boolean;
}

export function BackupRestorePage({ embedded = false }: BackupRestorePageProps) {
  const { t } = useTranslation("backup");

  const content = (
    <>
      {!embedded && <PageHeader title={t("title")} description={t("description")} />}
      <div className="mx-auto grid max-w-5xl gap-6 lg:grid-cols-2">
        <SystemBackupPanel />
        <SystemRestorePanel />
      </div>
    </>
  );

  if (embedded) return <div className="space-y-6">{content}</div>;

  return <PageShell contentClassName="space-y-6">{content}</PageShell>;
}
