import { useState } from "react";
import { useTranslation } from "react-i18next";
import { ChevronDown } from "lucide-react";
import { Input } from "@/components/ui/input";
import { Switch } from "@/components/ui/switch";
import { Badge } from "@/components/ui/badge";
import type { MemoryConfig, DreamingConfig } from "@/types/agent";
import { InfoLabel, numOrUndef } from "./config-section";

interface MemorySectionProps {
  value: MemoryConfig;
  onChange: (v: MemoryConfig) => void;
}

export function MemorySection({ value, onChange }: MemorySectionProps) {
  const { t } = useTranslation("agents");
  const s = "configSections.memory";
  const ds = "configSections.dreaming";
  const [showAdvanced, setShowAdvanced] = useState(false);
  const dreaming: DreamingConfig = value.dreaming ?? {};
  const setDreaming = (patch: Partial<DreamingConfig>) =>
    onChange({ ...value, dreaming: { ...dreaming, ...patch } });
  const autoInjectEnabled = value.auto_inject_enabled ?? true;
  const setAutoInject = (patch: Partial<MemoryConfig>) => onChange({ ...value, ...patch });

  return (
    <section className="space-y-3">
      <div>
        <h3 className="text-sm font-medium">{t(`${s}.title`)}</h3>
        <p className="text-xs text-muted-foreground">{t(`${s}.description`)}</p>
      </div>
      <div className="rounded-lg border p-3 space-y-4 sm:p-4">
        <div className="flex items-center gap-2">
          <Switch
            checked={value.enabled ?? true}
            onCheckedChange={(v) => onChange({ ...value, enabled: v })}
          />
          <InfoLabel tip={t(`${s}.enabledTip`)}>{t(`${s}.enabled`)}</InfoLabel>
        </div>

        <div className="rounded-md border border-dashed p-3 space-y-3">
          <div className="flex items-center gap-2">
            <Switch
              checked={autoInjectEnabled}
              onCheckedChange={(v) => setAutoInject({ auto_inject_enabled: v })}
            />
            <InfoLabel tip={t(`${s}.autoInjectEnabledTip`, "Enable or disable automatic L0 memory injection into the system prompt.")}>
              {t(`${s}.autoInjectEnabled`, "Auto Inject")}
            </InfoLabel>
          </div>
          <div className="max-w-sm space-y-2">
            <InfoLabel tip={t(`${s}.autoInjectMaxTokensTip`, "Maximum tokens reserved for injected memory context.")}>
              {t(`${s}.autoInjectMaxTokens`, "Auto Inject Max Tokens")}
            </InfoLabel>
            <Input
              type="number"
              placeholder="200"
              value={value.auto_inject_max_tokens ?? ""}
              onChange={(e) => setAutoInject({ auto_inject_max_tokens: numOrUndef(e.target.value) })}
              className="text-base md:text-sm"
            />
          </div>
        </div>

        <button
          type="button"
          onClick={() => setShowAdvanced(!showAdvanced)}
          className="flex w-full items-center justify-between rounded-md border px-3 py-2 text-xs font-medium text-muted-foreground transition-colors hover:text-foreground"
        >
          <span>{t(`${s}.advanced`, "高级设置")}</span>
          <ChevronDown className={`h-3.5 w-3.5 transition-transform ${showAdvanced ? "rotate-180" : ""}`} />
        </button>

        {showAdvanced && (
          <div className="space-y-4 rounded-md border border-dashed p-3">
            <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
              <div className="space-y-2">
                <InfoLabel tip={t(`${s}.autoInjectThresholdTip`, "Minimum relevance score required before memory is injected.")}>
                  {t(`${s}.autoInjectThreshold`, "Auto Inject Threshold")}
                </InfoLabel>
                <Input
                  type="number"
                  step="0.01"
                  placeholder="0.3"
                  value={value.auto_inject_threshold ?? ""}
                  onChange={(e) => setAutoInject({ auto_inject_threshold: numOrUndef(e.target.value) })}
                  className="text-base md:text-sm"
                />
              </div>
              <div className="space-y-2">
                <InfoLabel tip={t(`${s}.maxResultsTip`)}>{t(`${s}.maxResults`)}</InfoLabel>
                <Input
                  type="number"
                  placeholder="6"
                  value={value.max_results ?? ""}
                  onChange={(e) => onChange({ ...value, max_results: numOrUndef(e.target.value) })}
                  className="text-base md:text-sm"
                />
              </div>
            </div>

            <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
              <div className="space-y-2">
                <InfoLabel tip={t(`${s}.maxChunkLenTip`)}>{t(`${s}.maxChunkLen`)}</InfoLabel>
                <Input
                  type="number"
                  placeholder="1000"
                  value={value.max_chunk_len ?? ""}
                  onChange={(e) => onChange({ ...value, max_chunk_len: numOrUndef(e.target.value) })}
                  className="text-base md:text-sm"
                />
              </div>
              <div className="space-y-2">
                <InfoLabel tip={t(`${s}.chunkOverlapTip`)}>{t(`${s}.chunkOverlap`)}</InfoLabel>
                <Input
                  type="number"
                  placeholder="200"
                  value={value.chunk_overlap ?? ""}
                  onChange={(e) => onChange({ ...value, chunk_overlap: numOrUndef(e.target.value) })}
                  className="text-base md:text-sm"
                />
              </div>
            </div>

            <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
              <div className="space-y-2">
                <InfoLabel tip={t(`${s}.minScoreTip`)}>{t(`${s}.minScore`)}</InfoLabel>
                <Input
                  type="number"
                  step="0.01"
                  placeholder="0.35"
                  value={value.min_score ?? ""}
                  onChange={(e) => onChange({ ...value, min_score: numOrUndef(e.target.value) })}
                  className="text-base md:text-sm"
                />
              </div>
              <div className="space-y-2">
                <InfoLabel tip={t(`${ds}.thresholdTip`)}>{t(`${ds}.threshold`)}</InfoLabel>
                <Input
                  type="number"
                  placeholder="5"
                  value={dreaming.threshold ?? ""}
                  onChange={(e) => setDreaming({ threshold: numOrUndef(e.target.value) })}
                  className="text-base md:text-sm"
                />
              </div>
            </div>

            <div className="rounded-md border border-dashed p-3 space-y-4">
              <div>
                <h4 className="text-sm font-medium">{t(`${ds}.title`)}</h4>
                <p className="text-xs text-muted-foreground">{t(`${ds}.description`)}</p>
              </div>
              <div className="flex items-center gap-2">
                <Switch
                  checked={dreaming.enabled ?? true}
                  onCheckedChange={(v) => setDreaming({ enabled: v })}
                />
                <InfoLabel tip={t(`${ds}.enabledTip`)}>{t(`${ds}.enabled`)}</InfoLabel>
              </div>
              <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
                <div className="space-y-2">
                  <InfoLabel tip={t(`${ds}.debounceMsTip`)}>{t(`${ds}.debounceMs`)}</InfoLabel>
                  <Input
                    type="number"
                    placeholder="600000"
                    value={dreaming.debounce_ms ?? ""}
                    onChange={(e) => setDreaming({ debounce_ms: numOrUndef(e.target.value) })}
                    className="text-base md:text-sm"
                  />
                </div>
                <div className="flex items-center gap-2 self-end">
                  <Switch
                    checked={dreaming.verbose_log ?? false}
                    onCheckedChange={(v) => setDreaming({ verbose_log: v })}
                  />
                  <InfoLabel tip={t(`${ds}.verboseLogTip`)}>{t(`${ds}.verboseLog`)}</InfoLabel>
                </div>
              </div>
            </div>
          </div>
        )}

        <div className="rounded-md border border-dashed border-border/70 bg-muted/30 px-3 py-2 text-xs text-muted-foreground">
          <Badge variant="secondary" className="mr-2">FTS5</Badge>
          {t(`${s}.ftsOnly`, "FTS5 full-text search is used. Vector weights and embedding configuration are disabled.")}
        </div>
      </div>
    </section>
  );
}
