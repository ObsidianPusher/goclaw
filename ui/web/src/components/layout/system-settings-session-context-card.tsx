import { Layers3, Scissors, Zap } from "lucide-react";
import { useTranslation } from "react-i18next";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Switch } from "@/components/ui/switch";
import type { SessionContextSettingsState } from "./system-settings-constants";

interface SystemSettingsSessionContextCardProps {
  value: SessionContextSettingsState;
  onChange: (value: SessionContextSettingsState) => void;
}

function updateField(
  value: SessionContextSettingsState,
  onChange: (value: SessionContextSettingsState) => void,
  patch: Partial<SessionContextSettingsState>,
) {
  onChange({ ...value, ...patch });
}

export function SystemSettingsSessionContextCard({
  value,
  onChange,
}: SystemSettingsSessionContextCardProps) {
  const { t } = useTranslation("system-settings");

  return (
    <Card className="border-emerald-200 dark:border-emerald-800">
      <CardHeader>
        <CardTitle className="flex items-center gap-2 text-base">
          <Layers3 className="h-4 w-4 text-emerald-500" />
          {t("sessionContext.title")}
        </CardTitle>
        <CardDescription>{t("sessionContext.description")}</CardDescription>
      </CardHeader>
      <CardContent className="space-y-5 pt-0">
        <div className="space-y-4 rounded-lg border border-emerald-200/70 bg-emerald-50/40 p-4 dark:border-emerald-900 dark:bg-emerald-950/20">
          <div className="flex items-center gap-2 text-sm font-medium">
            <Zap className="h-4 w-4 text-emerald-600" />
            {t("sessionContext.compactionGroup")}
          </div>
          <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
            <div className="space-y-1.5">
              <Label className="text-sm font-medium">{t("sessionContext.compactionTriggerPercent")}</Label>
              <Input
                type="number"
                min={1}
                max={100}
                step={1}
                value={value.compactionMaxHistorySharePct}
                onChange={(e) => updateField(value, onChange, { compactionMaxHistorySharePct: e.target.value })}
                placeholder="85"
                className="max-w-[140px] text-base md:text-sm"
              />
              <p className="text-xs text-muted-foreground">{t("sessionContext.compactionTriggerPercentHint")}</p>
            </div>
            <div className="space-y-1.5">
              <Label className="text-sm font-medium">{t("sessionContext.compactionKeepLastMessages")}</Label>
              <Input
                type="number"
                min={1}
                step={1}
                value={value.compactionKeepLastMessages}
                onChange={(e) => updateField(value, onChange, { compactionKeepLastMessages: e.target.value })}
                placeholder="4"
                className="max-w-[140px] text-base md:text-sm"
              />
              <p className="text-xs text-muted-foreground">{t("sessionContext.compactionKeepLastMessagesHint")}</p>
            </div>
            <div className="space-y-1.5">
              <Label className="text-sm font-medium">{t("sessionContext.compactionReserveTokensFloor")}</Label>
              <Input
                type="number"
                min={0}
                step={1000}
                value={value.compactionReserveTokensFloor}
                onChange={(e) => updateField(value, onChange, { compactionReserveTokensFloor: e.target.value })}
                placeholder="20000"
                className="max-w-[180px] text-base md:text-sm"
              />
              <p className="text-xs text-muted-foreground">{t("sessionContext.compactionReserveTokensFloorHint")}</p>
            </div>
            <div className="space-y-1.5">
              <Label className="text-sm font-medium">{t("sessionContext.compactionMemoryFlushSoftThresholdTokens")}</Label>
              <Input
                type="number"
                min={0}
                step={100}
                value={value.compactionMemoryFlushSoftThresholdTokens}
                onChange={(e) => updateField(value, onChange, { compactionMemoryFlushSoftThresholdTokens: e.target.value })}
                placeholder="4000"
                className="max-w-[180px] text-base md:text-sm"
              />
              <p className="text-xs text-muted-foreground">{t("sessionContext.compactionMemoryFlushSoftThresholdTokensHint")}</p>
            </div>
          </div>
          <div className="flex items-center justify-between rounded-md border bg-background px-3 py-3">
            <div className="space-y-0.5">
              <Label className="text-sm font-medium">{t("sessionContext.compactionMemoryFlushEnabled")}</Label>
              <p className="text-xs text-muted-foreground">{t("sessionContext.compactionMemoryFlushEnabledHint")}</p>
            </div>
            <Switch
              checked={value.compactionMemoryFlushEnabled}
              onCheckedChange={(checked) => updateField(value, onChange, { compactionMemoryFlushEnabled: checked })}
            />
          </div>
        </div>

        <div className="space-y-4 rounded-lg border border-blue-200/70 bg-blue-50/40 p-4 dark:border-blue-900 dark:bg-blue-950/20">
          <div className="flex items-center gap-2 text-sm font-medium">
            <Scissors className="h-4 w-4 text-blue-600" />
            {t("sessionContext.pruningGroup")}
          </div>
          <div className="flex items-center justify-between rounded-md border bg-background px-3 py-3">
            <div className="space-y-0.5">
              <Label className="text-sm font-medium">{t("sessionContext.pruningEnabled")}</Label>
              <p className="text-xs text-muted-foreground">{t("sessionContext.pruningEnabledHint")}</p>
            </div>
            <Switch
              checked={value.pruningEnabled}
              onCheckedChange={(checked) => updateField(value, onChange, { pruningEnabled: checked })}
            />
          </div>
          <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
            <div className="space-y-1.5">
              <Label className="text-sm font-medium">{t("sessionContext.pruningTtl")}</Label>
              <Input
                value={value.pruningTtl}
                onChange={(e) => updateField(value, onChange, { pruningTtl: e.target.value })}
                placeholder="5m"
                className="max-w-[180px] text-base md:text-sm"
              />
              <p className="text-xs text-muted-foreground">{t("sessionContext.pruningTtlHint")}</p>
            </div>
            <div className="space-y-1.5">
              <Label className="text-sm font-medium">{t("sessionContext.pruningKeepLastAssistants")}</Label>
              <Input
                type="number"
                min={0}
                step={1}
                value={value.pruningKeepLastAssistants}
                onChange={(e) => updateField(value, onChange, { pruningKeepLastAssistants: e.target.value })}
                placeholder="3"
                className="max-w-[140px] text-base md:text-sm"
              />
              <p className="text-xs text-muted-foreground">{t("sessionContext.pruningKeepLastAssistantsHint")}</p>
            </div>
            <div className="space-y-1.5">
              <Label className="text-sm font-medium">{t("sessionContext.pruningSoftTrimRatioPct")}</Label>
              <Input
                type="number"
                min={0}
                max={100}
                step={1}
                value={value.pruningSoftTrimRatioPct}
                onChange={(e) => updateField(value, onChange, { pruningSoftTrimRatioPct: e.target.value })}
                placeholder="30"
                className="max-w-[140px] text-base md:text-sm"
              />
              <p className="text-xs text-muted-foreground">{t("sessionContext.pruningSoftTrimRatioPctHint")}</p>
            </div>
            <div className="space-y-1.5">
              <Label className="text-sm font-medium">{t("sessionContext.pruningHardClearRatioPct")}</Label>
              <Input
                type="number"
                min={0}
                max={100}
                step={1}
                value={value.pruningHardClearRatioPct}
                onChange={(e) => updateField(value, onChange, { pruningHardClearRatioPct: e.target.value })}
                placeholder="50"
                className="max-w-[140px] text-base md:text-sm"
              />
              <p className="text-xs text-muted-foreground">{t("sessionContext.pruningHardClearRatioPctHint")}</p>
            </div>
            <div className="space-y-1.5">
              <Label className="text-sm font-medium">{t("sessionContext.pruningMinPrunableToolChars")}</Label>
              <Input
                type="number"
                min={0}
                step={1000}
                value={value.pruningMinPrunableToolChars}
                onChange={(e) => updateField(value, onChange, { pruningMinPrunableToolChars: e.target.value })}
                placeholder="50000"
                className="max-w-[180px] text-base md:text-sm"
              />
              <p className="text-xs text-muted-foreground">{t("sessionContext.pruningMinPrunableToolCharsHint")}</p>
            </div>
          </div>
          <div className="grid grid-cols-1 gap-4 sm:grid-cols-3">
            <div className="space-y-1.5">
              <Label className="text-sm font-medium">{t("sessionContext.pruningSoftTrimMaxChars")}</Label>
              <Input
                type="number"
                min={0}
                step={100}
                value={value.pruningSoftTrimMaxChars}
                onChange={(e) => updateField(value, onChange, { pruningSoftTrimMaxChars: e.target.value })}
                placeholder="4000"
                className="text-base md:text-sm"
              />
            </div>
            <div className="space-y-1.5">
              <Label className="text-sm font-medium">{t("sessionContext.pruningSoftTrimHeadChars")}</Label>
              <Input
                type="number"
                min={0}
                step={100}
                value={value.pruningSoftTrimHeadChars}
                onChange={(e) => updateField(value, onChange, { pruningSoftTrimHeadChars: e.target.value })}
                placeholder="1500"
                className="text-base md:text-sm"
              />
            </div>
            <div className="space-y-1.5">
              <Label className="text-sm font-medium">{t("sessionContext.pruningSoftTrimTailChars")}</Label>
              <Input
                type="number"
                min={0}
                step={100}
                value={value.pruningSoftTrimTailChars}
                onChange={(e) => updateField(value, onChange, { pruningSoftTrimTailChars: e.target.value })}
                placeholder="1500"
                className="text-base md:text-sm"
              />
            </div>
          </div>
          <div className="flex items-center justify-between rounded-md border bg-background px-3 py-3">
            <div className="space-y-0.5">
              <Label className="text-sm font-medium">{t("sessionContext.pruningHardClearEnabled")}</Label>
              <p className="text-xs text-muted-foreground">{t("sessionContext.pruningHardClearEnabledHint")}</p>
            </div>
            <Switch
              checked={value.pruningHardClearEnabled}
              onCheckedChange={(checked) => updateField(value, onChange, { pruningHardClearEnabled: checked })}
            />
          </div>
          <div className="space-y-1.5">
            <Label className="text-sm font-medium">{t("sessionContext.pruningHardClearPlaceholder")}</Label>
            <Input
              value={value.pruningHardClearPlaceholder}
              onChange={(e) => updateField(value, onChange, { pruningHardClearPlaceholder: e.target.value })}
              placeholder="[Old tool result content cleared]"
              className="text-base md:text-sm"
            />
            <p className="text-xs text-muted-foreground">{t("sessionContext.pruningHardClearPlaceholderHint")}</p>
          </div>
        </div>
      </CardContent>
    </Card>
  );
}
