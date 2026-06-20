import { useMemo, useState } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Card, CardContent } from "@/components/ui/card";
import { TooltipProvider } from "@/components/ui/tooltip";
import { InfoTip } from "@/pages/setup/info-tip";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { PROVIDER_TYPES, getProviderTypeInfo, suggestUniqueProviderAlias } from "@/constants/providers";
import { useProviders } from "@/pages/providers/hooks/use-providers";
import { slugify } from "@/lib/slug";
import type { ProviderData, ProviderInput } from "@/types/provider";

interface StepProviderProps {
  onComplete: (provider: ProviderData) => void;
  existingProvider?: ProviderData | null;
}

export function StepProvider({ onComplete, existingProvider }: StepProviderProps) {
  const { t } = useTranslation("setup");
  const { providers, createProvider, updateProvider } = useProviders();

  const isEditing = !!existingProvider;

  const defaultType = existingProvider?.provider_type ?? "openai_compat";
  const [providerType, setProviderType] = useState(defaultType);
  const [name, setName] = useState(existingProvider?.name ?? suggestUniqueProviderAlias(providers, { baseAlias: "openai" }));
  const [apiKey, setApiKey] = useState("");
  const [apiBase, setApiBase] = useState(
    existingProvider?.api_base ?? getProviderTypeInfo(defaultType)?.apiBase ?? "https://api.openai.com/v1",
  );
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");

  const handleTypeChange = (value: string) => {
    setProviderType(value);
    const preset = getProviderTypeInfo(value);
    setName(existingProvider?.name ?? slugify(value.replace(/_compat|_native/g, "")));
    setApiBase(preset?.apiBase || "");
    setApiKey("");
    setError("");
  };

  const apiBasePlaceholder = useMemo(
    () => getProviderTypeInfo(providerType)?.placeholder
      || getProviderTypeInfo(providerType)?.apiBase
      || "https://api.example.com/v1",
    [providerType],
  );

  const handleSubmit = async () => {
    if (!isEditing && !apiKey.trim()) { setError(t("provider.errors.apiKeyRequired")); return; }
    setLoading(true);
    setError("");
    try {
      if (isEditing) {
        const patch: Record<string, unknown> = {
          name: name.trim(),
          provider_type: providerType,
          api_base: apiBase.trim() || undefined,
        };
        // Only include api_key if user entered a new one
        if (apiKey.trim()) patch.api_key = apiKey.trim();
        await updateProvider(existingProvider!.id, patch as Partial<ProviderInput>);
        onComplete({ ...existingProvider!, ...patch } as ProviderData);
      } else {
        const provider = await createProvider({
          name: name.trim(),
          provider_type: providerType,
          api_base: apiBase.trim() || undefined,
          api_key: apiKey.trim(),
          enabled: true,
        }) as ProviderData;
        onComplete(provider);
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : t("provider.errors.failedCreate"));
    } finally {
      setLoading(false);
    }
  };

  return (
    <Card className="py-0 gap-0">
      <CardContent className="space-y-4 px-6 py-5">
        <TooltipProvider>
          <div className="space-y-1">
            <h2 className="text-lg font-semibold">{t("provider.title")}</h2>
            <p className="text-sm text-muted-foreground">{t("provider.description")}</p>
          </div>

          <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
            <div className="space-y-2">
              <Label className="inline-flex items-center gap-1.5">
                {t("provider.providerType")}
                <InfoTip text={t("provider.providerTypeHint")} />
              </Label>
              <Select value={providerType} onValueChange={handleTypeChange}>
                <SelectTrigger><SelectValue /></SelectTrigger>
                <SelectContent>
                  {PROVIDER_TYPES.map((t) => (
                    <SelectItem key={t.value} value={t.value}>{t.label}</SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </div>
            <div className="space-y-2">
              <Label className="inline-flex items-center gap-1.5">
                {t("provider.name")}
                <InfoTip text={t("provider.nameHint")} />
              </Label>
              <Input
                value={name}
                onChange={(e) => setName(slugify(e.target.value))}
              />
            </div>
          </div>

          <div className="space-y-2">
            <Label className="inline-flex items-center gap-1.5">
              {t("provider.apiKey")}
              <InfoTip text={t("provider.apiKeyHint")} />
            </Label>
            <Input
              type="password"
              value={apiKey}
              onChange={(e) => setApiKey(e.target.value)}
              placeholder="sk-..."
            />
          </div>

          <div className="space-y-2">
            <Label className="inline-flex items-center gap-1.5">
              {t("provider.apiBase")}
              <InfoTip text={t("provider.apiBaseHint")} />
            </Label>
            <Input
              value={apiBase}
              onChange={(e) => setApiBase(e.target.value)}
              placeholder={apiBasePlaceholder}
            />
          </div>

          {error && <p className="text-sm text-destructive">{error}</p>}

          <div className="flex justify-end">
            <Button onClick={handleSubmit} disabled={loading || (!isEditing && !apiKey.trim())}>
              {loading
                ? isEditing ? t("provider.updating", "Updating...") : t("provider.creating")
                : isEditing ? t("provider.update", "Update") : t("provider.create")}
            </Button>
          </div>
        </TooltipProvider>
      </CardContent>
    </Card>
  );
}
