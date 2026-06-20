import { useEffect, useMemo, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { Copy } from "lucide-react";
import { StickySaveBar } from "@/components/shared/sticky-save-bar";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Switch } from "@/components/ui/switch";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { getProviderTypeInfo } from "@/constants/providers";
import { toast } from "@/stores/use-toast-store";
import { useProviderModels } from "../hooks/use-provider-models";
import { useProviderVerify } from "../hooks/use-provider-verify";
import { ProviderReasoningSection } from "./provider-reasoning-section";
import { ProviderEmbeddingSection } from "./provider-embedding-section";
import {
  buildProviderSettingsWithReasoningDefaults,
  deriveLegacyThinkingLevel,
  getEmbeddingSettings,
  getProviderReasoningDefaults,
} from "@/types/provider";
import type { ProviderData, ProviderInput } from "@/types/provider";
import {
  NO_API_KEY_TYPES,
  NO_EMBEDDING_TYPES,
  getProviderDisplayName,
  getProviderTypeLabel,
  SIMPLE_REASONING_LEVELS,
  isProviderDraftDirty,
  providerFormSignature,
} from "./provider-overview-helpers";

interface ProviderOverviewProps {
  provider: ProviderData;
  onUpdate: (id: string, data: ProviderInput) => Promise<void>;
}

export function ProviderOverview({ provider, onUpdate }: ProviderOverviewProps) {
  const { t } = useTranslation("providers");
  const { t: tc } = useTranslation("common");
  const { models: providerModels, reasoningDefaults: providerReasoningDefaults } = useProviderModels(provider.id);

  const typeInfo = getProviderTypeInfo(provider.provider_type);
  const typeLabel = getProviderTypeLabel(provider.provider_type, typeInfo?.label ?? "");
  const showApiKey = !NO_API_KEY_TYPES.has(provider.provider_type);
  const showEmbedding = !NO_EMBEDDING_TYPES.has(provider.provider_type);
  const embeddingConfigEnabled = false;

  const initialReasoningDefaults = getProviderReasoningDefaults(provider.settings) ?? providerReasoningDefaults ?? null;
  const initialReasoningEffort = initialReasoningDefaults?.effort ?? "off";
  const initialReasoningFallback = initialReasoningDefaults?.fallback ?? "downgrade";
  const initEmb = getEmbeddingSettings(provider.settings);

  const [displayName, setDisplayName] = useState(getProviderDisplayName(provider));
  const [apiKey, setApiKey] = useState(provider.api_key || "");
  const [enabled, setEnabled] = useState(provider.enabled);
  const [embEnabled, setEmbEnabled] = useState(initEmb?.enabled ?? false);
  const [embModel, setEmbModel] = useState(initEmb?.model ?? "");
  const [embApiBase, setEmbApiBase] = useState(initEmb?.api_base ?? "");
  const [reasoningThinkingLevel, setReasoningThinkingLevel] = useState(deriveLegacyThinkingLevel(initialReasoningEffort));
  const [reasoningEffort, setReasoningEffort] = useState(initialReasoningEffort);
  const [reasoningFallback, setReasoningFallback] = useState(initialReasoningFallback);
  const [reasoningExpert, setReasoningExpert] = useState(
    Boolean(initialReasoningDefaults) && (!SIMPLE_REASONING_LEVELS.has(initialReasoningEffort) || initialReasoningFallback !== "downgrade"),
  );
  const [reasoningPreviewModel, setReasoningPreviewModel] = useState("");
  const [saving, setSaving] = useState(false);
  const syncedProviderIDRef = useRef(provider.id);

  const reasoningCapableModels = useMemo(
    () => providerModels.filter((model) => (model.reasoning?.levels?.length ?? 0) > 0),
    [providerModels],
  );
  const reasoningPreviewEntry = useMemo(
    () => reasoningCapableModels.find((model) => model.id === reasoningPreviewModel) ?? reasoningCapableModels[0] ?? null,
    [reasoningCapableModels, reasoningPreviewModel],
  );
  const reasoningPreviewCapability = reasoningPreviewEntry?.reasoning ?? null;
  const showReasoningDefaults = Boolean(initialReasoningDefaults) || reasoningCapableModels.length > 0;

  const savedFormSig = useMemo(
    () => providerFormSignature({
      displayName: getProviderDisplayName(provider),
      apiKey: provider.api_key || "",
      savedAPIKey: provider.api_key || "",
      showApiKey,
      enabled: provider.enabled,
      embEnabled: initEmb?.enabled ?? false,
      embModel: initEmb?.model ?? "",
      embApiBase: initEmb?.api_base ?? "",
      reasoningEffort: initialReasoningDefaults?.effort ?? "off",
      reasoningFallback: initialReasoningDefaults?.fallback ?? "downgrade",
    }),
    [
      initEmb?.api_base,
      initEmb?.enabled,
      initEmb?.model,
      initialReasoningDefaults?.effort,
      initialReasoningDefaults?.fallback,
      provider.api_key,
      provider.display_name,
      provider.enabled,
      showApiKey,
    ],
  );
  const savedFormSigRef = useRef(savedFormSig);
  const draftFormSig = useMemo(
    () => providerFormSignature({
      displayName,
      apiKey,
      savedAPIKey: provider.api_key || "",
      showApiKey,
      enabled,
      embEnabled,
      embModel,
      embApiBase,
      reasoningEffort: reasoningExpert ? reasoningEffort : reasoningThinkingLevel,
      reasoningFallback: reasoningExpert ? reasoningFallback : "downgrade",
    }),
    [
      apiKey,
      displayName,
      embApiBase,
      embEnabled,
      embModel,
      enabled,
      provider.api_key,
      reasoningEffort,
      reasoningExpert,
      reasoningFallback,
      reasoningThinkingLevel,
      showApiKey,
    ],
  );

  useEffect(() => {
    const nextID = provider.id;
    const es = getEmbeddingSettings(provider.settings);
    const reasoning = getProviderReasoningDefaults(provider.settings) ?? providerReasoningDefaults;
    const syncFromProvider = () => {
      setEmbEnabled(es?.enabled ?? false);
      setEmbModel(es?.model ?? "");
      setEmbApiBase(es?.api_base ?? "");
      const nextEffort = reasoning?.effort ?? "off";
      const nextFallback = reasoning?.fallback ?? "downgrade";
      setReasoningEffort(nextEffort);
      setReasoningFallback(nextFallback);
      setReasoningThinkingLevel(deriveLegacyThinkingLevel(nextEffort));
      setReasoningExpert(!SIMPLE_REASONING_LEVELS.has(nextEffort) || nextFallback !== "downgrade");
      setDisplayName(getProviderDisplayName(provider));
      setApiKey(provider.api_key || "");
      setEnabled(provider.enabled);
    };
    if (nextID !== syncedProviderIDRef.current) {
      syncedProviderIDRef.current = nextID;
      savedFormSigRef.current = savedFormSig;
      syncFromProvider();
      return;
    }
    const previousSig = savedFormSigRef.current;
    if (savedFormSig === previousSig) return;
    if (draftFormSig === previousSig) syncFromProvider();
    savedFormSigRef.current = savedFormSig;
  }, [draftFormSig, provider.api_key, provider.display_name, provider.enabled, provider.id, provider.settings, providerReasoningDefaults, savedFormSig]);

  useEffect(() => {
    if (reasoningCapableModels.length === 0) {
      if (reasoningPreviewModel !== "") setReasoningPreviewModel("");
      return;
    }
    if (reasoningCapableModels.some((model) => model.id === reasoningPreviewModel)) return;
    setReasoningPreviewModel(reasoningCapableModels[0]?.id ?? "");
  }, [reasoningCapableModels, reasoningPreviewModel]);

  const { verifyEmbedding, embVerifying, embResult, resetEmb } = useProviderVerify();
  useEffect(() => {
    resetEmb();
  }, [embModel, resetEmb]);

  const handleSave = async () => {
    setSaving(true);
    try {
      const nextDisplayName = displayName.trim();
      const submittedAPIKey = showApiKey && apiKey && apiKey !== "***" ? apiKey : "";
      const data: ProviderInput = {
        name: provider.name,
        display_name: nextDisplayName || undefined,
        provider_type: provider.provider_type,
        enabled,
      };
      if (submittedAPIKey) data.api_key = submittedAPIKey;

      let nextSettings = { ...((provider.settings || {}) as Record<string, unknown>) };
      if (showEmbedding && embeddingConfigEnabled) {
        nextSettings = {
          ...nextSettings,
          embedding: embEnabled
            ? {
                enabled: true,
                model: embModel.trim() || undefined,
                api_base: embApiBase.trim() || undefined,
              }
            : { enabled: false },
        };
      }
      nextSettings = buildProviderSettingsWithReasoningDefaults(
        nextSettings,
        showReasoningDefaults
          ? {
              effort: reasoningExpert ? reasoningEffort : reasoningThinkingLevel,
              fallback: reasoningExpert ? reasoningFallback : "downgrade",
            }
          : null,
      );
      data.settings = nextSettings;

      await onUpdate(provider.id, data);
      setDisplayName(nextDisplayName);
      setEmbModel(embModel.trim());
      setEmbApiBase(embApiBase.trim());
      if (submittedAPIKey) setApiKey("***");
    } finally {
      setSaving(false);
    }
  };

  const isDirty = isProviderDraftDirty(
    {
      displayName,
      apiKey,
      enabled,
      embEnabled,
      embModel,
      embApiBase,
      reasoningEffort: reasoningExpert ? reasoningEffort : reasoningThinkingLevel,
      reasoningFallback: reasoningExpert ? reasoningFallback : "downgrade",
    },
    {
      displayName: getProviderDisplayName(provider),
      apiKey: provider.api_key || "",
      savedAPIKey: provider.api_key || "",
      showApiKey,
      enabled: provider.enabled,
      embEnabled: initEmb?.enabled ?? false,
      embModel: initEmb?.model ?? "",
      embApiBase: initEmb?.api_base ?? "",
      reasoningEffort: initialReasoningDefaults?.effort ?? "off",
      reasoningFallback: initialReasoningDefaults?.fallback ?? "downgrade",
    },
  );

  return (
    <div className="space-y-4">
      <section className="space-y-4 overflow-hidden rounded-lg border p-3 sm:p-4">
        <h3 className="text-sm font-medium">{t("detail.identity")}</h3>
        <div className="space-y-2">
          <Label htmlFor="displayName">{t("form.displayName")}</Label>
          <Input
            id="displayName"
            value={displayName}
            onChange={(event) => setDisplayName(event.target.value)}
            placeholder={t("form.displayNamePlaceholder")}
            className="text-base md:text-sm"
          />
        </div>
        <div className="space-y-2">
          <Label>{t("detail.providerType")}</Label>
          <div className="flex items-center gap-2">
            <Badge variant="outline">{typeLabel}</Badge>
          </div>
        </div>
        <div className="space-y-2">
          <Label>{t("form.name")}</Label>
          <div className="flex items-center gap-2">
            <code className="flex-1 rounded-md border bg-muted px-3 py-2 font-mono text-sm text-muted-foreground">
              {provider.name}
            </code>
            <Button
              type="button"
              variant="outline"
              size="icon"
              className="size-9 shrink-0"
              onClick={() => {
                navigator.clipboard.writeText(provider.name).catch(() => {});
                toast.success(tc("copy"));
              }}
            >
              <Copy className="h-4 w-4" />
            </Button>
          </div>
        </div>
      </section>

      {showReasoningDefaults ? (
        <ProviderReasoningSection
          reasoningThinkingLevel={reasoningThinkingLevel}
          setReasoningThinkingLevel={setReasoningThinkingLevel}
          reasoningEffort={reasoningEffort}
          setReasoningEffort={setReasoningEffort}
          reasoningFallback={reasoningFallback}
          setReasoningFallback={(value: string) => setReasoningFallback(value as typeof reasoningFallback)}
          reasoningExpert={reasoningExpert}
          setReasoningExpert={setReasoningExpert}
          setReasoningPreviewModel={setReasoningPreviewModel}
          reasoningCapableModels={reasoningCapableModels}
          reasoningPreviewEntry={reasoningPreviewEntry}
          reasoningPreviewCapability={reasoningPreviewCapability}
        />
      ) : null}

      {showApiKey ? (
        <section className="space-y-3 overflow-hidden rounded-lg border p-3 sm:p-4">
          <h3 className="text-sm font-medium">{t("detail.apiKeySection")}</h3>
          <div className="space-y-2">
            <Label htmlFor="apiKey">{t("form.apiKey")}</Label>
            <Input
              id="apiKey"
              type="password"
              value={apiKey}
              onChange={(event) => setApiKey(event.target.value)}
              placeholder={t("form.apiKeyEditPlaceholder")}
              className="text-base md:text-sm"
            />
            <p className="text-xs text-muted-foreground">{t("form.apiKeySetHint")}</p>
          </div>
        </section>
      ) : null}

      {showEmbedding ? (
        <ProviderEmbeddingSection
          disabled={!embeddingConfigEnabled}
          embEnabled={embEnabled}
          setEmbEnabled={setEmbEnabled}
          embModel={embModel}
          setEmbModel={setEmbModel}
          embApiBase={embApiBase}
          setEmbApiBase={setEmbApiBase}
          onVerify={() => verifyEmbedding(provider.id, embModel.trim() || undefined, undefined)}
          verifying={embVerifying}
          verifyResult={embResult}
        />
      ) : null}

      <section className="space-y-3 overflow-hidden rounded-lg border p-3 sm:p-4">
        <h3 className="text-sm font-medium">{t("detail.statusSection")}</h3>
        <div className="flex items-center justify-between gap-4">
          <div className="space-y-0.5">
            <Label htmlFor="enabled" className="text-sm font-medium">{t("form.enabled")}</Label>
            <p className="text-xs text-muted-foreground">{t("detail.enabledDesc")}</p>
          </div>
          <Switch id="enabled" checked={enabled} onCheckedChange={setEnabled} />
        </div>
      </section>

      <StickySaveBar onSave={handleSave} saving={saving} disabled={!isDirty} />
    </div>
  );
}
