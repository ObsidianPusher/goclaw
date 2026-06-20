import { normalizeReasoningEffort, normalizeReasoningFallback } from "@/types/provider";

export const NO_API_KEY_TYPES = new Set<string>();

export const NO_EMBEDDING_TYPES = new Set(["anthropic_native"]);

export const SIMPLE_REASONING_LEVELS = new Set(["off", "low", "medium", "high"]);
export const ADVANCED_REASONING_LEVELS = ["off", "auto", "none", "minimal", "low", "medium", "high", "xhigh"] as const;
export const REASONING_FALLBACKS = ["downgrade", "provider_default", "off"] as const;

/** Serialize reasoning config for dirty-check comparison */
export function reasoningSignature(effort: string, fallback: string): string {
  return JSON.stringify({
    effort: normalizeReasoningEffort(effort) || "off",
    fallback: normalizeReasoningFallback(fallback),
  });
}

/** Return non-empty API key value for comparison (handles masked "***") */
export function comparableAPIKeyValue(
  apiKey: string,
  savedAPIKey: string,
  showApiKey: boolean,
): string {
  if (!showApiKey) return "";
  if (apiKey === "***") return "";
  if (apiKey === "" && savedAPIKey === "***") return "";
  return apiKey;
}

/** Build a serializable form signature for dirty-check comparison */
export function providerFormSignature(input: {
  displayName: string;
  apiKey: string;
  savedAPIKey: string;
  showApiKey: boolean;
  enabled: boolean;
  embEnabled: boolean;
  embModel: string;
  embApiBase: string;
  reasoningEffort: string;
  reasoningFallback: string;
}): string {
  return JSON.stringify({
    displayName: input.displayName,
    apiKey: comparableAPIKeyValue(input.apiKey, input.savedAPIKey, input.showApiKey),
    enabled: input.enabled,
    embEnabled: input.embEnabled,
    embModel: input.embModel,
    embApiBase: input.embApiBase,
    reasoning: reasoningSignature(input.reasoningEffort, input.reasoningFallback),
  });
}

export interface ProviderDraftState {
  displayName: string;
  apiKey: string;
  enabled: boolean;
  embEnabled: boolean;
  embModel: string;
  embApiBase: string;
  reasoningEffort: string;
  reasoningFallback: string;
}

export function isProviderDraftDirty(
  draft: ProviderDraftState,
  saved: ProviderDraftState & { savedAPIKey: string; showApiKey: boolean },
): boolean {
  return providerFormSignature({
    displayName: draft.displayName,
    apiKey: draft.apiKey,
    savedAPIKey: saved.savedAPIKey,
    showApiKey: saved.showApiKey,
    enabled: draft.enabled,
    embEnabled: draft.embEnabled,
    embModel: draft.embModel,
    embApiBase: draft.embApiBase,
    reasoningEffort: draft.reasoningEffort,
    reasoningFallback: draft.reasoningFallback,
  }) !== providerFormSignature({
    displayName: saved.displayName,
    apiKey: saved.savedAPIKey,
    savedAPIKey: saved.savedAPIKey,
    showApiKey: saved.showApiKey,
    enabled: saved.enabled,
    embEnabled: saved.embEnabled,
    embModel: saved.embModel,
    embApiBase: saved.embApiBase,
    reasoningEffort: saved.reasoningEffort,
    reasoningFallback: saved.reasoningFallback,
  });
}

export function getProviderDisplayName(provider: { display_name?: string; name: string }): string {
  return provider.display_name || provider.name;
}

export function getProviderTypeLabel(
  providerType: string,
  fallbackLabel: string,
): string {
  return fallbackLabel || providerType;
}

export function getProviderKeySignature(
  provider: { api_key?: string },
  showApiKey: boolean,
): string {
  return comparableAPIKeyValue(provider.api_key || "", provider.api_key || "", showApiKey);
}
