import { useState, useEffect, useCallback } from "react";
import { useTranslation } from "react-i18next";
import {
  Settings2,
  Loader2,
  Save,
  Info,
  ExternalLink,
  Network,
  Cog,
  ShieldCheck,
  Sparkles,
  Eye,
  MessageSquareText,
  Brain,
} from "lucide-react";
import { Link } from "react-router";
import { Dialog, DialogContent, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Button } from "@/components/ui/button";
import { Label } from "@/components/ui/label";
import { Input } from "@/components/ui/input";
import { Switch } from "@/components/ui/switch";
import { Card, CardContent, CardHeader, CardTitle, CardDescription } from "@/components/ui/card";
import { FeatureSwitchGroup } from "@/components/shared/feature-switch-group";
import type { FeatureSwitchItem } from "@/components/shared/feature-switch-group";
import { ProviderModelSelect } from "@/components/shared/provider-model-select";
import { useHttp } from "@/hooks/use-ws";
import { toast } from "@/stores/use-toast-store";
import { DEFAULTS, parseBool, type InitState } from "./system-settings-constants";
import { SystemSettingsCompactionCard } from "./system-settings-compaction-card";
import { SystemSettingsSessionContextCard } from "./system-settings-session-context-card";
import {
  buildSessionContextSystemConfigUpdates,
  shareToPercentString,
} from "./system-settings-session-context-utils";

interface SystemSettingsModalProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
}

interface KGSettings {
  extract_on_memory_write?: boolean;
  extraction_provider?: string;
  extraction_model?: string;
  min_confidence?: number;
}

export function SystemSettingsModal({ open, onOpenChange }: SystemSettingsModalProps) {
  const { t } = useTranslation("system-settings");
  const http = useHttp();

  const [loading, setLoading] = useState(false);
  const [saving, setSaving] = useState(false);
  const [init, setInit] = useState<InitState>(DEFAULTS);

  // UX Behavior
  const [toolStatus, setToolStatus] = useState(true);
  const [blockReply, setBlockReply] = useState(false);
  const [intentClassify, setIntentClassify] = useState(true);
  const [dialogRetryCount, setDialogRetryCount] = useState("5");
  const [backgroundRetryCount, setBackgroundRetryCount] = useState("5");
  const [backupOutputDir, setBackupOutputDir] = useState("");
  const [backupIntervalMinutes, setBackupIntervalMinutes] = useState("");

  // Shared system LLM
  const [llmProvider, setLlmProvider] = useState("");
  const [llmModel, setLlmModel] = useState("");

  // Compaction
  const [compThreshold, setCompThreshold] = useState("");
  const [compKeepRecent, setCompKeepRecent] = useState("");
  const [compMaxTokens, setCompMaxTokens] = useState("");
  const [sessionContext, setSessionContext] = useState(DEFAULTS.sessionContext);

  // Knowledge Graph
  const [kgAutoExtract, setKgAutoExtract] = useState(false);
  const [kgLegacyProvider, setKgLegacyProvider] = useState("");
  const [kgLegacyModel, setKgLegacyModel] = useState("");
  const [kgMinConfidence, setKgMinConfidence] = useState("0.75");

  const applyConfigs = useCallback((
    configs: Record<string, string>,
    kgSettings?: KGSettings,
  ) => {
    const llmProviderValue = configs["llm.provider"] ?? "";
    const llmModelValue = configs["llm.model"] ?? "";
    const sharedProvider = llmProviderValue || configs["background.provider"] || configs["compaction.provider"] || kgSettings?.extraction_provider || "";
    const sharedModel = llmProviderValue
      ? llmModelValue
      : configs["background.model"] || configs["compaction.model"] || kgSettings?.extraction_model || "";

    const s: InitState = {
      toolStatus: parseBool(configs["gateway.tool_status"], true),
      blockReply: parseBool(configs["gateway.block_reply"], false),
      intentClassify: parseBool(configs["gateway.intent_classify"], true),
      dialogRetryCount: configs["request.dialog_retry_count"] ?? "5",
      backgroundRetryCount: configs["request.background_retry_count"] ?? "5",
      backupOutputDir: configs["backup.output_dir"] ?? "",
      backupIntervalMinutes: configs["backup.interval_minutes"] ?? "",
      llmProvider: sharedProvider,
      llmModel: sharedModel,
      compThreshold: configs["compaction.threshold"] ?? "",
      compKeepRecent: configs["compaction.keep_recent"] ?? "",
      compMaxTokens: configs["compaction.max_tokens"] ?? "",
      sessionContext: {
        compactionMaxHistorySharePct: shareToPercentString(configs["agent.compaction.max_history_share"]),
        compactionReserveTokensFloor: configs["agent.compaction.reserve_tokens_floor"] ?? "",
        compactionKeepLastMessages: configs["agent.compaction.keep_last_messages"] ?? "",
        compactionMemoryFlushEnabled: parseBool(configs["agent.compaction.memory_flush_enabled"], true),
        compactionMemoryFlushSoftThresholdTokens: configs["agent.compaction.memory_flush_soft_threshold_tokens"] ?? "",
        pruningEnabled: (configs["agent.context_pruning.mode"] ?? "off") === "cache-ttl",
        pruningTtl: configs["agent.context_pruning.ttl"] ?? "",
        pruningKeepLastAssistants: configs["agent.context_pruning.keep_last_assistants"] ?? "",
        pruningSoftTrimRatioPct: shareToPercentString(configs["agent.context_pruning.soft_trim_ratio"]),
        pruningHardClearRatioPct: shareToPercentString(configs["agent.context_pruning.hard_clear_ratio"]),
        pruningMinPrunableToolChars: configs["agent.context_pruning.min_prunable_tool_chars"] ?? "",
        pruningSoftTrimMaxChars: configs["agent.context_pruning.soft_trim_max_chars"] ?? "",
        pruningSoftTrimHeadChars: configs["agent.context_pruning.soft_trim_head_chars"] ?? "",
        pruningSoftTrimTailChars: configs["agent.context_pruning.soft_trim_tail_chars"] ?? "",
        pruningHardClearEnabled: parseBool(configs["agent.context_pruning.hard_clear_enabled"], true),
        pruningHardClearPlaceholder: configs["agent.context_pruning.hard_clear_placeholder"] ?? "",
      },
      kgAutoExtract: !!kgSettings?.extract_on_memory_write,
      kgLegacyProvider: kgSettings?.extraction_provider ?? "",
      kgLegacyModel: kgSettings?.extraction_model ?? "",
      kgMinConfidence: String(kgSettings?.min_confidence ?? 0.75),
    };

    setInit(s);
    setToolStatus(s.toolStatus);
    setBlockReply(s.blockReply);
    setIntentClassify(s.intentClassify);
    setDialogRetryCount(s.dialogRetryCount);
    setBackgroundRetryCount(s.backgroundRetryCount);
    setBackupOutputDir(s.backupOutputDir);
    setBackupIntervalMinutes(s.backupIntervalMinutes);
    setLlmProvider(s.llmProvider);
    setLlmModel(s.llmModel);
    setCompThreshold(s.compThreshold);
    setCompKeepRecent(s.compKeepRecent);
    setCompMaxTokens(s.compMaxTokens);
    setSessionContext(s.sessionContext);
    setKgAutoExtract(s.kgAutoExtract);
    setKgLegacyProvider(s.kgLegacyProvider);
    setKgLegacyModel(s.kgLegacyModel);
    setKgMinConfidence(s.kgMinConfidence);
  }, []);

  useEffect(() => {
    if (!open) return;
    setLoading(true);
    Promise.all([
      http.get<Record<string, string>>("/v1/system-configs"),
      http.get<{ settings?: Record<string, unknown> }>("/v1/tools/builtin/knowledge_graph_search")
        .then((r) => r.settings as KGSettings | undefined)
        .catch(() => undefined),
    ])
      .then(([configs, kgSettings]) => applyConfigs(configs, kgSettings))
      .catch((err) => toast.error(err instanceof Error ? err.message : t("loadFailed")))
      .finally(() => setLoading(false));
  }, [open, http, applyConfigs, t]);

  const handleSave = async () => {
    setSaving(true);
    try {
      const updates: Record<string, string> = {};
      if (toolStatus !== init.toolStatus) updates["gateway.tool_status"] = String(toolStatus);
      if (blockReply !== init.blockReply) updates["gateway.block_reply"] = String(blockReply);
      if (intentClassify !== init.intentClassify) updates["gateway.intent_classify"] = String(intentClassify);
      if (dialogRetryCount !== init.dialogRetryCount) updates["request.dialog_retry_count"] = dialogRetryCount;
      if (backgroundRetryCount !== init.backgroundRetryCount) updates["request.background_retry_count"] = backgroundRetryCount;
      if (backupOutputDir !== init.backupOutputDir) updates["backup.output_dir"] = backupOutputDir;
      if (backupIntervalMinutes !== init.backupIntervalMinutes) updates["backup.interval_minutes"] = backupIntervalMinutes;
      if (llmProvider !== init.llmProvider) updates["llm.provider"] = llmProvider;
      if (llmModel !== init.llmModel) updates["llm.model"] = llmModel;
      if (compThreshold !== init.compThreshold) updates["compaction.threshold"] = compThreshold;
      if (compKeepRecent !== init.compKeepRecent) updates["compaction.keep_recent"] = compKeepRecent;
      if (compMaxTokens !== init.compMaxTokens) updates["compaction.max_tokens"] = compMaxTokens;
      Object.assign(
        updates,
        buildSessionContextSystemConfigUpdates(init.sessionContext, sessionContext),
      );

      for (const [key, value] of Object.entries(updates)) {
        await http.put(`/v1/system-configs/${key}`, { value });
      }

      if (kgAutoExtract !== init.kgAutoExtract || kgMinConfidence !== init.kgMinConfidence) {
        await http.put("/v1/tools/builtin/knowledge_graph_search", {
          settings: {
            extraction_provider: kgLegacyProvider,
            extraction_model: kgLegacyModel,
            min_confidence: Number(kgMinConfidence) || 0.75,
            extract_on_memory_write: kgAutoExtract,
          },
        });
      }

      toast.success(t("saved"));
      onOpenChange(false);
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t("saveFailed"));
    } finally {
      setSaving(false);
    }
  };

  const uxItems: FeatureSwitchItem[] = [
    {
      icon: Eye,
      iconClass: "text-blue-500",
      label: t("ux.toolStatus"),
      hint: t("ux.toolStatusHint"),
      checked: toolStatus,
      onCheckedChange: setToolStatus,
      infoWhenOn: t("ux.toolStatusInfo"),
      infoClass: "border-blue-200 bg-blue-50 text-blue-700 dark:border-blue-800 dark:bg-blue-950/30 dark:text-blue-300",
    },
    {
      icon: MessageSquareText,
      iconClass: "text-emerald-500",
      label: t("ux.blockReply"),
      hint: t("ux.blockReplyHint"),
      checked: blockReply,
      onCheckedChange: setBlockReply,
      infoWhenOn: t("ux.blockReplyInfo"),
      infoClass: "border-emerald-200 bg-emerald-50 text-emerald-700 dark:border-emerald-800 dark:bg-emerald-950/30 dark:text-emerald-300",
    },
    {
      icon: Brain,
      iconClass: "text-orange-500",
      label: t("ux.intentClassify"),
      hint: t("ux.intentClassifyHint"),
      checked: intentClassify,
      onCheckedChange: setIntentClassify,
      infoWhenOn: t("ux.intentClassifyInfo"),
      infoClass: "border-orange-200 bg-orange-50 text-orange-700 dark:border-orange-800 dark:bg-orange-950/30 dark:text-orange-300",
    },
  ];

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="flex max-h-[90vh] w-[95vw] flex-col sm:max-w-3xl">
        <DialogHeader>
          <DialogTitle className="flex items-center gap-2">
            <Settings2 className="h-5 w-5" />
            {t("title")}
          </DialogTitle>
        </DialogHeader>

        {loading ? (
          <div className="flex flex-1 items-center justify-center py-12">
            <Loader2 className="h-6 w-6 animate-spin text-muted-foreground" />
          </div>
        ) : (
          <div className="min-h-0 flex-1 space-y-4 overflow-y-auto px-4 sm:px-6">
            <Card className="border-sky-200 dark:border-sky-800">
              <CardHeader>
                <CardTitle className="flex items-center gap-2 text-base">
                  <Sparkles className="h-4 w-4 text-sky-500" />
                  {t("llm.title")}
                </CardTitle>
                <CardDescription>{t("llm.description")}</CardDescription>
              </CardHeader>
              <CardContent className="space-y-4 pt-0">
                <ProviderModelSelect
                  provider={llmProvider}
                  onProviderChange={(value) => {
                    setLlmProvider(value);
                    setLlmModel("");
                  }}
                  model={llmModel}
                  onModelChange={setLlmModel}
                  allowEmpty
                  providerLabel={t("llm.provider")}
                  modelLabel={t("llm.model")}
                  providerTip={t("llm.providerTip")}
                  modelTip={t("llm.modelTip")}
                  providerPlaceholder={t("llm.providerPlaceholder")}
                  modelPlaceholder={t("llm.modelPlaceholder")}
                />
                <div className="flex items-start gap-2 rounded-md border border-sky-200 bg-sky-50 px-3 py-2 text-xs text-sky-700 dark:border-sky-800 dark:bg-sky-950/30 dark:text-sky-300">
                  <Info className="mt-0.5 h-3.5 w-3.5 shrink-0" />
                  <span>{t("llm.info")}</span>
                </div>
              </CardContent>
            </Card>

            <Card className="border-violet-200 dark:border-violet-800">
              <CardHeader>
                <CardTitle className="flex items-center gap-2 text-base">
                  <Network className="h-4 w-4 text-violet-500" />
                  {t("kg.title")}
                </CardTitle>
                <CardDescription>{t("kg.description")}</CardDescription>
              </CardHeader>
              <CardContent className="space-y-4 pt-0">
                <div className="flex items-center justify-between rounded-md border px-3 py-3">
                  <div className="space-y-0.5">
                    <Label htmlFor="kgAutoExtract" className="text-sm font-medium">{t("kg.autoExtract")}</Label>
                    <p className="text-xs text-muted-foreground">{t("kg.autoExtractHint")}</p>
                  </div>
                  <Switch id="kgAutoExtract" checked={kgAutoExtract} onCheckedChange={setKgAutoExtract} />
                </div>
                <div className="space-y-1.5">
                  <Label htmlFor="kgMinConf" className="text-xs">{t("kg.minConfidence")}</Label>
                  <Input
                    id="kgMinConf"
                    type="number"
                    min={0}
                    max={1}
                    step={0.05}
                    placeholder="0.75"
                    value={kgMinConfidence}
                    onChange={(e) => setKgMinConfidence(e.target.value)}
                    className="max-w-[120px] text-base md:text-sm"
                  />
                  <p className="text-xs text-muted-foreground">{t("kg.minConfidenceHint")}</p>
                </div>
                <div className="flex items-start gap-2 rounded-md border border-violet-200 bg-violet-50 px-3 py-2 text-xs text-violet-700 dark:border-violet-800 dark:bg-violet-950/30 dark:text-violet-300">
                  <Info className="mt-0.5 h-3.5 w-3.5 shrink-0" />
                  <span>{t("kg.info")}</span>
                </div>
              </CardContent>
            </Card>

            <Card className="border-slate-200 dark:border-slate-700">
              <CardHeader>
                <CardTitle className="flex items-center gap-2 text-base">
                  <Cog className="h-4 w-4 text-slate-500" />
                  {t("bg.title")}
                </CardTitle>
                <CardDescription>{t("bg.description")}</CardDescription>
              </CardHeader>
              <CardContent className="space-y-4 pt-0">
                <div className="flex items-start gap-2 rounded-md border border-slate-200 bg-slate-50 px-3 py-2 text-xs text-slate-700 dark:border-slate-700 dark:bg-slate-950/30 dark:text-slate-300">
                  <Info className="mt-0.5 h-3.5 w-3.5 shrink-0" />
                  <span>{t("bg.info")}</span>
                </div>
              </CardContent>
            </Card>

            <FeatureSwitchGroup title={t("ux.title")} description={t("ux.description")} items={uxItems} />

            <Card className="border-cyan-200 dark:border-cyan-800">
              <CardHeader>
                <CardTitle className="flex items-center gap-2 text-base">
                  <Network className="h-4 w-4 text-cyan-500" />
                  {t("retry.title")}
                </CardTitle>
                <CardDescription>{t("retry.description")}</CardDescription>
              </CardHeader>
              <CardContent className="space-y-4 pt-0">
                <div className="space-y-1.5">
                  <Label htmlFor="dialogRetryCount" className="text-xs">{t("retry.dialogRetryCount")}</Label>
                  <Input
                    id="dialogRetryCount"
                    type="number"
                    min={0}
                    step={1}
                    value={dialogRetryCount}
                    onChange={(e) => setDialogRetryCount(e.target.value)}
                    placeholder="5"
                    className="max-w-[180px] text-base md:text-sm"
                  />
                  <p className="text-xs text-muted-foreground">{t("retry.dialogRetryCountHint")}</p>
                </div>
                <div className="space-y-1.5">
                  <Label htmlFor="backgroundRetryCount" className="text-xs">{t("retry.backgroundRetryCount")}</Label>
                  <Input
                    id="backgroundRetryCount"
                    type="number"
                    min={0}
                    step={1}
                    value={backgroundRetryCount}
                    onChange={(e) => setBackgroundRetryCount(e.target.value)}
                    placeholder="5"
                    className="max-w-[180px] text-base md:text-sm"
                  />
                  <p className="text-xs text-muted-foreground">{t("retry.backgroundRetryCountHint")}</p>
                </div>
              </CardContent>
            </Card>

            <Card className="border-amber-200 dark:border-amber-800">
              <CardHeader>
                <CardTitle className="flex items-center gap-2 text-base">
                  <ShieldCheck className="h-4 w-4 text-amber-500" />
                  {t("backup.title", { defaultValue: "系统备份" })}
                </CardTitle>
                <CardDescription>{t("backup.description", { defaultValue: "配置系统备份目录与自动执行间隔。" })}</CardDescription>
              </CardHeader>
              <CardContent className="space-y-4 pt-0">
                <div className="space-y-1.5">
                  <Label htmlFor="backupOutputDir" className="text-xs">{t("backup.outputDir", { defaultValue: "备份输出目录" })}</Label>
                  <Input
                    id="backupOutputDir"
                    value={backupOutputDir}
                    onChange={(e) => setBackupOutputDir(e.target.value)}
                    placeholder={t("backup.outputDirPlaceholder", { defaultValue: "./data/backups" })}
                    className="text-base md:text-sm"
                  />
                </div>
                <div className="space-y-1.5">
                  <Label htmlFor="backupIntervalMinutes" className="text-xs">{t("backup.intervalMinutes", { defaultValue: "自动备份间隔（分钟）" })}</Label>
                  <Input
                    id="backupIntervalMinutes"
                    type="number"
                    min={0}
                    step={1}
                    value={backupIntervalMinutes}
                    onChange={(e) => setBackupIntervalMinutes(e.target.value)}
                    placeholder="0"
                    className="max-w-[180px] text-base md:text-sm"
                  />
                  <p className="text-xs text-muted-foreground">{t("backup.intervalHint", { defaultValue: "0 表示关闭自动备份" })}</p>
                </div>
              </CardContent>
            </Card>

            <SystemSettingsCompactionCard
              compThreshold={compThreshold}
              setCompThreshold={setCompThreshold}
              compKeepRecent={compKeepRecent}
              setCompKeepRecent={setCompKeepRecent}
              compMaxTokens={compMaxTokens}
              setCompMaxTokens={setCompMaxTokens}
            />
            <SystemSettingsSessionContextCard
              value={sessionContext}
              onChange={setSessionContext}
            />
          </div>
        )}

        <div className="flex flex-col gap-3 border-t pt-4 shrink-0">
          <div className="flex items-center justify-between gap-2">
            <Link to="/config" onClick={() => onOpenChange(false)} className="flex items-center gap-1 text-xs text-muted-foreground transition-colors hover:text-foreground">
              <ExternalLink className="h-3 w-3" />
              {t("moreConfig")}
            </Link>
            <div className="flex gap-2">
              <Button variant="outline" onClick={() => onOpenChange(false)} disabled={saving}>{t("cancel")}</Button>
              <Button onClick={handleSave} disabled={saving}>
                {saving ? <Loader2 className="mr-2 h-4 w-4 animate-spin" /> : <Save className="mr-2 h-4 w-4" />}
                {saving ? t("saving") : t("save")}
              </Button>
            </div>
          </div>
        </div>
      </DialogContent>
    </Dialog>
  );
}
