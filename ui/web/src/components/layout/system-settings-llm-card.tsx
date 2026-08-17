import { Cpu, Info } from "lucide-react";
import { useTranslation } from "react-i18next";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { ProviderModelSelect } from "../shared/provider-model-select";

interface SystemSettingsLlmCardProps {
  provider: string;
  setProvider: (v: string) => void;
  model: string;
  setModel: (v: string) => void;
}

export function SystemSettingsLlmCard({
  provider,
  setProvider,
  model,
  setModel,
}: SystemSettingsLlmCardProps) {
  const { t } = useTranslation("system-settings");

  return (
    <Card className="border-indigo-200 dark:border-indigo-800">
      <CardHeader>
        <CardTitle className="flex items-center gap-2 text-base">
          <Cpu className="h-4 w-4 text-indigo-500" />
          {t("llm.title")}
        </CardTitle>
        <CardDescription>{t("llm.description")}</CardDescription>
      </CardHeader>
      <CardContent className="space-y-4 pt-0">
        <ProviderModelSelect
          provider={provider}
          onProviderChange={(v) => {
            setProvider(v);
            setModel("");
          }}
          model={model}
          onModelChange={setModel}
          allowEmpty
          providerLabel={t("llm.provider")}
          modelLabel={t("llm.model")}
          providerTip={t("llm.providerTip")}
          modelTip={t("llm.modelTip")}
          providerPlaceholder={t("llm.providerPlaceholder")}
          modelPlaceholder={t("llm.modelPlaceholder")}
        />
        <div className="flex items-start gap-2 rounded-md border border-indigo-200 bg-indigo-50 px-3 py-2 text-xs text-indigo-700 dark:border-indigo-800 dark:bg-indigo-950/30 dark:text-indigo-300">
          <Info className="mt-0.5 h-3.5 w-3.5 shrink-0" />
          <span>{t("llm.info")}</span>
        </div>
      </CardContent>
    </Card>
  );
}
