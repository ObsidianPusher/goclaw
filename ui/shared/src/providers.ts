import { slugify } from "./slug";

export type SupportedProviderType =
  | "openai_compat"
  | "anthropic_native"
  | "gemini_native"
  | "openrouter"
  | "groq"
  | "deepseek"
  | "mistral"
  | "xai"
  | "minimax_native"
  | "cohere"
  | "perplexity"
  | "dashscope"
  | "bailian"
  | "chatgpt_oauth"
  | "claude_cli"
  | "yescale"
  | "zai"
  | "zai_coding"
  | "ollama"
  | "ollama_cloud"
  | "acp"
  | "novita"
  | "byteplus"
  | "byteplus_coding";

export type ProviderAliasSource = string | { name?: string | null };

function normalizeProviderAlias(value: ProviderAliasSource): string {
  if (typeof value === "string") return value.trim().toLowerCase();
  return value.name?.trim().toLowerCase() ?? "";
}

/**
 * Generate a stable, unique provider alias from a base name.
 * This is shared by web and desktop so provider naming stays consistent.
 */
export function suggestUniqueProviderAlias(
  existingProviders: ProviderAliasSource[],
  options?: { baseAlias?: string; excludeName?: string },
): string {
  const baseAlias = slugify(options?.baseAlias?.trim() || "openai") || "openai";
  const taken = new Set(existingProviders.map(normalizeProviderAlias).filter(Boolean));
  const excludeName = normalizeProviderAlias(options?.excludeName ?? "");

  if (excludeName) taken.delete(excludeName);
  if (!taken.has(baseAlias)) return baseAlias;

  let suffix = 2;
  while (taken.has(`${baseAlias}-${suffix}`)) {
    suffix += 1;
  }
  return `${baseAlias}-${suffix}`;
}
