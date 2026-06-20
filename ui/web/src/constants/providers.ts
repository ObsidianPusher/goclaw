import type { ProviderAliasSource, SupportedProviderType } from "../../../shared/src/providers";
import { suggestUniqueProviderAlias } from "../../../shared/src/providers";

export interface ProviderTypeInfo {
  value: SupportedProviderType;
  label: string;
  apiBase: string;
  placeholder: string;
}

export const PROVIDER_TYPES = [
  {
    value: "openai_compat",
    label: "OpenAI",
    apiBase: "https://api.openai.com/v1",
    placeholder: "https://api.openai.com/v1",
  },
  {
    value: "anthropic_native",
    label: "Anthropic",
    apiBase: "https://api.anthropic.com",
    placeholder: "https://api.anthropic.com",
  },
  {
    value: "gemini_native",
    label: "Gemini",
    apiBase: "https://generativelanguage.googleapis.com/v1beta",
    placeholder: "https://generativelanguage.googleapis.com/v1beta",
  },
  {
    value: "openrouter",
    label: "OpenRouter",
    apiBase: "https://openrouter.ai/api/v1",
    placeholder: "https://openrouter.ai/api/v1",
  },
  {
    value: "groq",
    label: "Groq",
    apiBase: "https://api.groq.com/openai/v1",
    placeholder: "https://api.groq.com/openai/v1",
  },
  {
    value: "deepseek",
    label: "DeepSeek",
    apiBase: "https://api.deepseek.com/v1",
    placeholder: "https://api.deepseek.com/v1",
  },
  {
    value: "mistral",
    label: "Mistral",
    apiBase: "https://api.mistral.ai/v1",
    placeholder: "https://api.mistral.ai/v1",
  },
  {
    value: "xai",
    label: "xAI",
    apiBase: "https://api.x.ai/v1",
    placeholder: "https://api.x.ai/v1",
  },
  {
    value: "minimax_native",
    label: "MiniMax",
    apiBase: "https://api.minimax.io/v1",
    placeholder: "https://api.minimax.io/v1",
  },
  {
    value: "cohere",
    label: "Cohere",
    apiBase: "https://api.cohere.com/v1",
    placeholder: "https://api.cohere.com/v1",
  },
  {
    value: "perplexity",
    label: "Perplexity",
    apiBase: "https://api.perplexity.ai",
    placeholder: "https://api.perplexity.ai",
  },
  {
    value: "dashscope",
    label: "DashScope",
    apiBase: "https://dashscope-intl.aliyuncs.com/compatible-mode/v1",
    placeholder: "https://dashscope-intl.aliyuncs.com/compatible-mode/v1",
  },
  {
    value: "bailian",
    label: "Bailian",
    apiBase: "https://coding-intl.dashscope.aliyuncs.com/v1",
    placeholder: "https://coding-intl.dashscope.aliyuncs.com/v1",
  },
  {
    value: "chatgpt_oauth",
    label: "ChatGPT OAuth",
    apiBase: "https://chatgpt.com/backend-api",
    placeholder: "https://chatgpt.com/backend-api",
  },
  {
    value: "claude_cli",
    label: "Claude CLI",
    apiBase: "claude",
    placeholder: "claude",
  },
  {
    value: "yescale",
    label: "Yescale",
    apiBase: "https://api.yescale.com/v1",
    placeholder: "https://api.yescale.com/v1",
  },
  {
    value: "zai",
    label: "Z.ai",
    apiBase: "https://api.z.ai/api/v1",
    placeholder: "https://api.z.ai/api/v1",
  },
  {
    value: "zai_coding",
    label: "Z.ai Coding",
    apiBase: "https://api.z.ai/coding/v1",
    placeholder: "https://api.z.ai/coding/v1",
  },
  {
    value: "ollama",
    label: "Ollama",
    apiBase: "http://localhost:11434/v1",
    placeholder: "http://localhost:11434/v1",
  },
  {
    value: "ollama_cloud",
    label: "Ollama Cloud",
    apiBase: "https://api.ollama.com/v1",
    placeholder: "https://api.ollama.com/v1",
  },
  {
    value: "acp",
    label: "ACP",
    apiBase: "claude",
    placeholder: "claude",
  },
  {
    value: "novita",
    label: "Novita",
    apiBase: "https://api.novita.ai/openai",
    placeholder: "https://api.novita.ai/openai",
  },
  {
    value: "byteplus",
    label: "BytePlus",
    apiBase: "https://ark.ap-southeast.bytepluses.com/api/v3",
    placeholder: "https://ark.ap-southeast.bytepluses.com/api/v3",
  },
  {
    value: "byteplus_coding",
    label: "BytePlus Coding",
    apiBase: "https://ark.ap-southeast.bytepluses.com/api/coding/v3",
    placeholder: "https://ark.ap-southeast.bytepluses.com/api/coding/v3",
  },
] as const satisfies readonly ProviderTypeInfo[];

export function getProviderTypeInfo(value: string): ProviderTypeInfo | undefined {
  return PROVIDER_TYPES.find((item) => item.value === value);
}

export type { ProviderAliasSource, SupportedProviderType };
export { suggestUniqueProviderAlias };
