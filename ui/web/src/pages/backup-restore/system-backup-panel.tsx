import { Download, RotateCcw, Database, FolderOpen, Clock3, RefreshCw } from "lucide-react";
import { useTranslation } from "react-i18next";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Separator } from "@/components/ui/separator";
import { OperationProgress } from "@/components/shared/operation-progress";
import { formatFileSize } from "@/lib/format";
import { useSystemBackup } from "./hooks/use-system-backup";

export function SystemBackupPanel() {
  const { t } = useTranslation("backup");
  const backup = useSystemBackup();

  if (backup.status === "running") {
    return (
      <Card>
        <CardHeader>
          <CardTitle className="text-base">{t("backup.running")}</CardTitle>
          <CardDescription>{backup.outputDir || t("backup.outputDirFallback", { defaultValue: "等待系统备份目录配置" })}</CardDescription>
        </CardHeader>
        <CardContent className="space-y-4">
          <OperationProgress steps={backup.steps} elapsed={backup.elapsed} />
          <div className="flex justify-end">
            <Button variant="outline" onClick={backup.cancel}>{t("cancel", { ns: "common" })}</Button>
          </div>
        </CardContent>
      </Card>
    );
  }

  if (backup.status === "complete") {
    return (
      <Card>
        <CardHeader>
          <CardTitle className="text-base text-emerald-600">{t("backup.complete")}</CardTitle>
          <CardDescription>{backup.outputDir || t("backup.outputDirFallback", { defaultValue: "备份已写入配置目录" })}</CardDescription>
        </CardHeader>
        <CardContent className="space-y-4">
          <OperationProgress steps={backup.steps} elapsed={backup.elapsed} />
          {backup.result && (
            <div className="grid gap-2 rounded-md border bg-muted/30 p-3 text-sm">
              <div className="flex items-center justify-between">
                <span className="text-muted-foreground">{t("backup.fileSize")}</span>
                <span className="font-mono text-xs">{formatFileSize(backup.result.total_bytes as number)}</span>
              </div>
              <div className="flex items-center justify-between">
                <span className="text-muted-foreground">{t("backup.schemaVersion")}</span>
                <span className="font-mono text-xs">{String(backup.result.schema_version)}</span>
              </div>
            </div>
          )}
          <div className="flex flex-wrap items-center justify-end gap-2">
            {backup.downloadReady && (
              <Button onClick={backup.download}>
                <Download className="mr-1.5 h-4 w-4" />
                {t("backup.download")}
              </Button>
            )}
            <Button variant="outline" onClick={() => void backup.refreshFiles()}>
              <RefreshCw className="mr-1.5 h-4 w-4" />
              {t("refresh", { ns: "common" })}
            </Button>
            <Button variant="ghost" onClick={backup.reset}>
              <RotateCcw className="mr-1.5 h-4 w-4" />
              {t("backup.newBackup")}
            </Button>
          </div>
        </CardContent>
      </Card>
    );
  }

  if (backup.status === "error") {
    return (
      <Card>
        <CardHeader>
          <CardTitle className="text-base text-destructive">{t("backup.errorTitle")}</CardTitle>
        </CardHeader>
        <CardContent className="space-y-4">
          <OperationProgress steps={backup.steps} elapsed={backup.elapsed} />
          {backup.error && (
            <div className="rounded-md border border-destructive/30 bg-destructive/5 p-3 text-sm text-destructive">
              {backup.error.detail}
            </div>
          )}
          <div className="flex justify-end">
            <Button variant="outline" onClick={backup.reset}>
              <RotateCcw className="mr-1.5 h-4 w-4" />
              {t("backup.newBackup")}
            </Button>
          </div>
        </CardContent>
      </Card>
    );
  }

  return (
    <Card className="h-full">
      <CardHeader>
        <CardTitle className="flex items-center gap-2 text-base">
          <Database className="h-4 w-4 text-primary" />
          {t("tabs.systemBackup")}
        </CardTitle>
        <CardDescription>{t("backup.description")}</CardDescription>
      </CardHeader>
      <CardContent className="space-y-4">
        <div className="grid gap-3 rounded-md border bg-muted/20 p-3 text-sm sm:grid-cols-2">
          <div className="space-y-1">
            <div className="flex items-center gap-2 text-muted-foreground"><FolderOpen className="h-4 w-4" />{t("backup.outputDir", { defaultValue: "输出目录" })}</div>
            <div className="font-mono text-xs break-all">{backup.outputDir || t("backup.outputDirFallback", { defaultValue: "未配置" })}</div>
          </div>
          <div className="space-y-1">
            <div className="flex items-center gap-2 text-muted-foreground"><Clock3 className="h-4 w-4" />{t("backup.autoInterval", { defaultValue: "自动间隔" })}</div>
            <div className="font-mono text-xs">{t("backup.autoIntervalValue", { defaultValue: "以系统配置为准" })}</div>
          </div>
        </div>

        <Separator />

        <div className="flex flex-wrap items-center justify-between gap-2">
          <div className="text-sm text-muted-foreground">{t("backup.latestCount", { count: backup.files.length, defaultValue: `${backup.files.length} 个备份文件` })}</div>
          <Button variant="outline" onClick={() => void backup.refreshFiles()}>
            <RefreshCw className="mr-1.5 h-4 w-4" />
            {t("refresh", { ns: "common" })}
          </Button>
        </div>

        <div className="flex justify-end">
          <Button onClick={() => backup.startBackup()}>
            {t("backup.start")}
          </Button>
        </div>
      </CardContent>
    </Card>
  );
}
