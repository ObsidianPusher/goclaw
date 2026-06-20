import { useState, useEffect } from "react";
import { Save, Loader2 } from "lucide-react";
import { useTranslation } from "react-i18next";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Switch } from "@/components/ui/switch";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { InfoLabel } from "@/components/shared/info-label";
import { ProviderModelSelect } from "@/components/shared/provider-model-select";
import { SubSection, Field } from "./ai-defaults-form-controls";
import type { AgentsConfig, AgentsDefaultsConfig } from "../config.types";

const DEFAULT: AgentsConfig = { defaults: {} };

interface Props {
  data: AgentsConfig | undefined;
  onSave: (value: AgentsConfig) => Promise<void>;
  saving: boolean;
}

export function AiDefaultsSection({ data, onSave, saving }: Props) {
  const { t } = useTranslation("config");
  const [draft, setDraft] = useState<AgentsConfig>(data ?? DEFAULT);
  const [dirty, setDirty] = useState(false);
  const [openSubs, setOpenSubs] = useState<Set<string>>(new Set());

  useEffect(() => {
    setDraft(data ?? DEFAULT);
    setDirty(false);
  }, [data]);

  const defaults: AgentsDefaultsConfig = draft.defaults ?? {};

  const updateDefaults = (patch: Partial<AgentsDefaultsConfig>) => {
    setDraft((prev) => ({ ...prev, defaults: { ...(prev.defaults ?? {}), ...patch } }));
    setDirty(true);
  };

  const updateNested = (key: keyof AgentsDefaultsConfig, patch: Record<string, unknown>) => {
    setDraft((prev) => ({
      ...prev,
      defaults: {
        ...(prev.defaults ?? {}),
        [key]: {
          ...((typeof prev.defaults?.[key] === "object" && prev.defaults?.[key] !== null
            ? prev.defaults[key]
            : {}) as Record<string, unknown>),
          ...patch,
        },
      },
    }));
    setDirty(true);
  };

  const toggleSub = (key: string) => {
    setOpenSubs((prev) => {
      const next = new Set(prev);
      if (next.has(key)) next.delete(key);
      else next.add(key);
      return next;
    });
  };

  if (!data) return null;

  const memory = defaults.memory ?? {};
  const compaction = defaults.compaction ?? {};
  const pruning = defaults.contextPruning ?? {};
  return (
    <Card>
      <CardHeader className="pb-3">
        <CardTitle className="text-base">{t("agents.title")}</CardTitle>
        <CardDescription>{t("agents.description")}</CardDescription>
      </CardHeader>
      <CardContent className="space-y-4">
        <ProviderModelSelect
          provider={defaults.provider ?? ""}
          onProviderChange={(v) => updateDefaults({ provider: v })}
          model={defaults.model ?? ""}
          onModelChange={(v) => updateDefaults({ model: v })}
          providerTip={t("agents.providerTip")}
          modelTip={t("agents.modelTip")}
          showVerify
        />

        <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-4">
          <div className="grid gap-1.5">
            <InfoLabel tip={t("agents.maxTokensTip")}>{t("agents.maxTokens")}</InfoLabel>
            <Input
              type="number"
              value={defaults.max_tokens ?? ""}
              onChange={(e) => updateDefaults({ max_tokens: Number(e.target.value) })}
              placeholder="8192"
            />
          </div>
          <div className="grid gap-1.5">
            <InfoLabel tip={t("agents.temperatureTip")}>{t("agents.temperature")}</InfoLabel>
            <Input
              type="number"
              step="0.1"
              value={defaults.temperature ?? ""}
              onChange={(e) => updateDefaults({ temperature: Number(e.target.value) })}
              placeholder="0.7"
              min={0}
              max={2}
            />
          </div>
          <div className="grid gap-1.5">
            <InfoLabel tip={t("agents.maxToolIterationsTip")}>{t("agents.maxToolIterations")}</InfoLabel>
            <Input
              type="number"
              value={defaults.max_tool_iterations ?? ""}
              onChange={(e) => updateDefaults({ max_tool_iterations: Number(e.target.value) })}
              placeholder="20"
            />
          </div>
          <div className="grid gap-1.5">
            <InfoLabel tip={t("agents.contextWindowTip")}>{t("agents.contextWindow")}</InfoLabel>
            <Input
              type="number"
              value={defaults.context_window ?? ""}
              onChange={(e) => updateDefaults({ context_window: Number(e.target.value) })}
              placeholder="200000"
            />
          </div>
        </div>

        <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
          <div className="grid gap-1.5">
            <InfoLabel tip={t("agents.workspaceTip")}>{t("agents.workspace")}</InfoLabel>
            <Input
              value={defaults.workspace ?? ""}
              onChange={(e) => updateDefaults({ workspace: e.target.value })}
              placeholder="~/.goclaw/workspace"
            />
          </div>
        </div>

        <SubSection
          title={t("agents.memory.title")}
          desc={t("agents.memory.desc")}
          open={openSubs.has("memory")}
          onToggle={() => toggleSub("memory")}
        >
          <div className="flex items-center justify-between">
            <Label>{t("agents.memory.enabled")}</Label>
            <Switch checked={memory.enabled !== false} onCheckedChange={(v) => updateNested("memory", { enabled: v })} />
          </div>
          <div className="flex items-center justify-between">
            <Label>{t("agents.memory.autoInjectEnabled", "Auto Inject")}</Label>
            <Switch checked={memory.auto_inject_enabled !== false} onCheckedChange={(v) => updateNested("memory", { auto_inject_enabled: v })} />
          </div>
          <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
            <Field
              label={t("agents.memory.autoInjectThreshold", "Auto Inject Threshold")}
              tip={t("agents.memory.autoInjectThresholdTip", "Minimum relevance score required before memory is injected.")}
              type="number"
              step="0.01"
              value={memory.auto_inject_threshold}
              onChange={(v) => updateNested("memory", { auto_inject_threshold: Number(v) })}
              placeholder="0.3"
            />
            <Field
              label={t("agents.memory.autoInjectMaxTokens", "Auto Inject Max Tokens")}
              tip={t("agents.memory.autoInjectMaxTokensTip", "Maximum tokens reserved for injected memory context.")}
              type="number"
              value={memory.auto_inject_max_tokens}
              onChange={(v) => updateNested("memory", { auto_inject_max_tokens: Number(v) })}
              placeholder="200"
            />
          </div>
          <div className="rounded-lg border border-dashed border-border/70 bg-muted/30 px-3 py-2 text-xs text-muted-foreground">
            {t("agents.memory.ftsOnly", "FTS5 full-text search is enabled. Embedding configuration is disabled.")}
          </div>
          <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
            <Field label={t("agents.memory.maxResults")} tip={t("agents.memory.maxResultsTip")} type="number" value={memory.max_results} onChange={(v) => updateNested("memory", { max_results: Number(v) })} placeholder="6" />
            <Field label={t("agents.memory.minScore")} tip={t("agents.memory.minScoreTip")} type="number" step="0.01" value={memory.min_score} onChange={(v) => updateNested("memory", { min_score: Number(v) })} placeholder="0.35" />
          </div>
          <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
            <Field label={t("agents.memory.maxChunkLen")} tip={t("agents.memory.maxChunkLenTip")} type="number" value={memory.max_chunk_len} onChange={(v) => updateNested("memory", { max_chunk_len: Number(v) })} placeholder="1000" />
            <Field label={t("agents.memory.chunkOverlap")} tip={t("agents.memory.chunkOverlapTip")} type="number" value={memory.chunk_overlap} onChange={(v) => updateNested("memory", { chunk_overlap: Number(v) })} placeholder="200" />
          </div>
        </SubSection>

        <SubSection
          title={t("agents.compaction.title")}
          desc={t("agents.compaction.desc")}
          open={openSubs.has("compaction")}
          onToggle={() => toggleSub("compaction")}
        >
          <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
            <Field label={t("agents.compaction.reserveTokensFloor")} tip={t("agents.compaction.reserveTokensFloorTip")} type="number" value={compaction.reserveTokensFloor} onChange={(v) => updateNested("compaction", { reserveTokensFloor: Number(v) })} placeholder="20000" />
            <Field label={t("agents.compaction.maxHistoryShare")} tip={t("agents.compaction.maxHistoryShareTip")} type="number" step="0.05" value={compaction.maxHistoryShare} onChange={(v) => updateNested("compaction", { maxHistoryShare: Number(v) })} placeholder="0.75" />
          </div>
        </SubSection>

        <SubSection
          title={t("agents.pruning.title")}
          desc={t("agents.pruning.desc")}
          open={openSubs.has("pruning")}
          onToggle={() => toggleSub("pruning")}
        >
          <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
            <div className="grid gap-1.5">
              <Label>{t("agents.pruning.mode")}</Label>
              <Select value={pruning.mode ?? "auto"} onValueChange={(v) => updateNested("contextPruning", { mode: v })}>
                <SelectTrigger><SelectValue /></SelectTrigger>
                <SelectContent>
                  <SelectItem value="off">Off</SelectItem>
                  <SelectItem value="cache-ttl">Cache TTL</SelectItem>
                </SelectContent>
              </Select>
            </div>
            <Field label={t("agents.pruning.keepLastAssistants")} tip={t("agents.pruning.keepLastAssistantsTip")} type="number" value={pruning.keepLastAssistants} onChange={(v) => updateNested("contextPruning", { keepLastAssistants: Number(v) })} placeholder="3" />
          </div>
        </SubSection>

        {dirty && (
          <div className="flex justify-end pt-2">
            <Button size="sm" onClick={async () => {
              try { await onSave(draft); } catch { /* toast shown by hook */ }
            }} disabled={saving} className="gap-1.5">
              {saving ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Save className="h-3.5 w-3.5" />}
              {saving ? t("saving") : t("save")}
            </Button>
          </div>
        )}
      </CardContent>
    </Card>
  );
}
