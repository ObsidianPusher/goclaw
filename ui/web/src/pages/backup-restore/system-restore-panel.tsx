import { useMemo, useState } from "react";
import { useTranslation } from "react-i18next";
import { RotateCcw, TriangleAlert, RefreshCw, ShieldCheck } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Switch } from "@/components/ui/switch";
import { Label } from "@/components/ui/label";
import { OperationProgress } from "@/components/shared/operation-progress";
import { ConfirmDialog } from "@/components/shared/confirm-dialog";
import { formatFileSize } from "@/lib/format";
import { useSystemRestore } from "./hooks/use-system-restore";

export function SystemRestorePanel() {
  const { t } = useTranslation("backup");
  const restore = useSystemRestore();
  const [selected, setSelected] = useState("");
  const [skipDb, setSkipDb] = useState(false);
  const [skipFiles, setSkipFiles] = useState(false);
  const [dryRun, setDryRun] = useState(false);
  const [confirmOpen, setConfirmOpen] = useState(false);
  const latestSentinel = "__latest__";

  const current = useMemo(() => (selected && selected !== latestSentinel ? restore.files.find((f) => f.file_name === selected) ?? null : null), [restore.files, selected]);

  const onConfirm = () => {
    setConfirmOpen(false);
    restore.startRestore({
      fileName: selected && selected !== latestSentinel ? selected : undefined,
      skipDb,
      skipFiles,
      dryRun,
    });
  };

  const reset = () => {
    setSelected("");
    setSkipDb(false);
    setSkipFiles(false);
    setDryRun(false);
    restore.reset();
  };

  if (restore.status === "running") {
    return (
      <Card className="h-full">
        <CardHeader>
          <CardTitle className="flex items-center gap-2 text-base">{t("restore.running")}</CardTitle>
          <CardDescription>{restore.outputDir || t("restore.outputDirFallback", { defaultValue: "从备份目录恢复" })}</CardDescription>
        </CardHeader>
        <CardContent className="space-y-4">
          <OperationProgress steps={restore.steps} elapsed={restore.elapsed} />
          <p className="flex items-center gap-2 text-xs text-amber-600 dark:text-amber-400">
            <TriangleAlert className="h-3.5 w-3.5" />
            {t("restore.doNotClose")}
          </p>
          <div className="flex justify-end">
            <Button variant="outline" onClick={restore.cancel}>{t("cancel", { ns: "common" })}</Button>
          </div>
        </CardContent>
      </Card>
    );
  }

  if (restore.status === "complete" && restore.result) {
    const r = restore.result as Record<string, unknown>;
    const warnings = (r.warnings ?? []) as string[];
    return (
      <Card className="h-full">
        <CardHeader>
          <CardTitle className="text-base text-emerald-600">{t("restore.complete")}</CardTitle>
          <CardDescription>{restore.outputDir || t("restore.outputDirFallback", { defaultValue: "恢复已完成" })}</CardDescription>
        </CardHeader>
        <CardContent className="space-y-4">
          <OperationProgress steps={restore.steps} elapsed={restore.elapsed} />
          <div className="rounded-md border bg-muted/30 p-3 text-sm space-y-1">
            <div className="flex justify-between gap-4">
              <span className="text-muted-foreground">{t("restore.dbRestored")}</span>
              <span>{String(r.database_restored) === "true" ? "Yes" : "No"}</span>
            </div>
            <div className="flex justify-between gap-4">
              <span className="text-muted-foreground">{t("restore.filesExtracted")}</span>
              <span className="font-mono text-xs">{String(r.files_extracted ?? 0)}</span>
            </div>
            {typeof r.bytes_extracted === "number" && r.bytes_extracted > 0 && (
              <div className="flex justify-between gap-4">
                <span className="text-muted-foreground">{t("restore.bytesExtracted")}</span>
                <span className="font-mono text-xs">{formatFileSize(r.bytes_extracted)}</span>
              </div>
            )}
            <div className="flex justify-between gap-4">
              <span className="text-muted-foreground">{t("restore.schemaVersion")}</span>
              <span className="font-mono text-xs">{String(r.schema_version ?? 0)}</span>
            </div>
          </div>
          {warnings.length > 0 && (
            <div className="space-y-1">
              <p className="text-xs font-medium text-amber-600">{t("restore.warnings")}</p>
              {warnings.map((w, i) => (
                <p key={i} className="text-xs text-amber-600">{w}</p>
              ))}
            </div>
          )}
          <div className="flex justify-end gap-2">
            <Button variant="outline" onClick={reset}>
              <RotateCcw className="mr-1.5 h-4 w-4" />
              {t("restore.newRestore")}
            </Button>
          </div>
        </CardContent>
      </Card>
    );
  }

  if (restore.status === "error") {
    return (
      <Card className="h-full">
        <CardHeader>
          <CardTitle className="text-base text-destructive">{t("restore.errorTitle")}</CardTitle>
        </CardHeader>
        <CardContent className="space-y-4">
          <OperationProgress steps={restore.steps} elapsed={restore.elapsed} />
          {restore.error && (
            <div className="rounded-md border border-destructive/30 bg-destructive/5 p-3 text-sm text-destructive">
              {restore.error.detail}
            </div>
          )}
          <div className="flex justify-end">
            <Button variant="outline" onClick={reset}>
              <RotateCcw className="mr-1.5 h-4 w-4" />
              {t("restore.tryAgain")}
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
          <ShieldCheck className="h-4 w-4 text-primary" />
          {t("tabs.systemRestore")}
        </CardTitle>
        <CardDescription>{t("restore.warning")}</CardDescription>
      </CardHeader>
      <CardContent className="space-y-4">
        <div className="rounded-md border border-amber-200 bg-amber-50 p-3 text-sm text-amber-900 dark:border-amber-900/50 dark:bg-amber-950/20 dark:text-amber-100">
          <div className="flex items-start gap-2">
            <TriangleAlert className="mt-0.5 h-4 w-4 shrink-0" />
            <span>{t("restore.warning")}</span>
          </div>
        </div>

        <div className="space-y-2">
          <Label>{t("restore.selectArchive", { defaultValue: "选择归档文件" })}</Label>
          <Select value={selected || latestSentinel} onValueChange={setSelected}>
            <SelectTrigger>
              <SelectValue placeholder={t("restore.selectArchivePlaceholder", { defaultValue: "默认使用最新归档" })} />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value={latestSentinel}>{t("restore.latestArchive", { defaultValue: "自动选择最新备份" })}</SelectItem>
              {restore.files.map((f) => (
                <SelectItem key={f.file_name} value={f.file_name}>
                  {f.file_name}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        </div>

        {current && (
          <div className="rounded-md border bg-muted/30 p-3 text-sm space-y-1">
            <div className="flex justify-between gap-4">
              <span className="text-muted-foreground">{t("backup.fileSize")}</span>
              <span className="font-mono text-xs">{formatFileSize(current.size_bytes)}</span>
            </div>
            <div className="flex justify-between gap-4">
              <span className="text-muted-foreground">{t("restore.schemaVersion")}</span>
              <span className="font-mono text-xs">{String(current.schema_version ?? 0)}</span>
            </div>
          </div>
        )}

        <div className="space-y-3">
          <label className="flex items-center gap-2 text-sm">
            <Switch checked={!skipDb} onCheckedChange={(v) => setSkipDb(!v)} />
            <span>{t("restore.options.restoreDb")}</span>
          </label>
          <label className="flex items-center gap-2 text-sm">
            <Switch checked={!skipFiles} onCheckedChange={(v) => setSkipFiles(!v)} />
            <span>{t("restore.options.restoreFiles")}</span>
          </label>
          <label className="flex items-center gap-2 text-sm">
            <Switch checked={dryRun} onCheckedChange={(v) => setDryRun(Boolean(v))} />
            <span>{t("restore.options.dryRun")}</span>
          </label>
        </div>

        <div className="flex flex-wrap items-center justify-between gap-2">
          <Button variant="outline" onClick={() => void restore.refreshFiles()}>
            <RefreshCw className="mr-1.5 h-4 w-4" />
            {t("refresh", { ns: "common" })}
          </Button>
          <div className="flex gap-2">
            <Button variant="outline" onClick={reset}>{t("cancel", { ns: "common" })}</Button>
            <Button variant="destructive" onClick={() => setConfirmOpen(true)}>
              {t("restore.start")}
            </Button>
          </div>
        </div>

        <ConfirmDialog
          open={confirmOpen}
          onOpenChange={setConfirmOpen}
          title={t("restore.confirmTitle")}
          description={t("restore.confirmDesc")}
          variant="destructive"
          onConfirm={onConfirm}
        />
      </CardContent>
    </Card>
  );
}
