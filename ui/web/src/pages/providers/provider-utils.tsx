import { Key } from "lucide-react";
import { useTranslation } from "react-i18next";
import { getProviderTypeInfo } from "@/constants/providers";
import type { ProviderData } from "./hooks/use-providers";

type BadgeVariant = "default" | "secondary" | "outline";

const SPECIAL_VARIANTS: Record<string, BadgeVariant> = {
  anthropic_native: "default",
  openai_compat: "secondary",
};

export function getProviderTypeBadge(providerType: string): { label: string; variant: BadgeVariant } {
  const typeInfo = getProviderTypeInfo(providerType);
  return {
    label: typeInfo?.label ?? providerType,
    variant: SPECIAL_VARIANTS[providerType] ?? "outline",
  };
}

export interface ChatGPTOAuthPoolOwnership {
  membersByOwner: Map<string, string[]>;
  ownerByMember: Map<string, string>;
  strategyByOwner: Map<string, "priority_order" | "round_robin">;
}

function getProviderPoolConfig(provider: ProviderData): {
  strategy: "priority_order" | "round_robin";
  members: string[];
} | null {
  if (provider.provider_type !== "chatgpt_oauth") return null;
  const settings = provider.settings;
  if (!settings || typeof settings !== "object") return null;
  const rawPool = settings.codex_pool;
  if (!rawPool || typeof rawPool !== "object") return null;

  const pool = rawPool as Record<string, unknown>;
  const strategy = pool.strategy === "round_robin" ? "round_robin" : "priority_order";
  const members = Array.from(
    new Set(
      Array.isArray(pool.extra_provider_names)
        ? pool.extra_provider_names
            .filter((name): name is string => typeof name === "string")
            .map((name) => name.trim())
            .filter(Boolean)
        : [],
    ),
  );

  return {
    strategy,
    members,
  };
}

export function getChatGPTOAuthPoolOwnership(providers: ProviderData[]): ChatGPTOAuthPoolOwnership {
  const membersByOwner = new Map<string, string[]>();
  const ownerByMember = new Map<string, string>();
  const strategyByOwner = new Map<string, "priority_order" | "round_robin">();
  const providersByName = new Map(providers.map((provider) => [provider.name, provider]));

  for (const provider of providers) {
    const poolConfig = getProviderPoolConfig(provider);
    if (!poolConfig) continue;

    const uniqueMembers: string[] = [];
    for (const memberName of poolConfig.members) {
      if (memberName === provider.name) continue;
      const memberProvider = providersByName.get(memberName);
      if (!memberProvider) continue;
      if (ownerByMember.has(memberName)) continue;

      ownerByMember.set(memberName, provider.name);
      uniqueMembers.push(memberName);
    }

    if (uniqueMembers.length > 0) {
      membersByOwner.set(provider.name, uniqueMembers);
    }
    strategyByOwner.set(provider.name, poolConfig.strategy);
  }

  return {
    membersByOwner,
    ownerByMember,
    strategyByOwner,
  };
}

export function ProviderApiKeyBadge({ provider }: { provider: ProviderData }) {
  const { t } = useTranslation("providers");
  if (provider.api_key === "***") {
    return (
      <span className="flex items-center gap-1 text-xs-plus text-muted-foreground">
        <Key className="h-3 w-3" />{t("card.apiKeySet")}
      </span>
    );
  }
  return <span className="text-xs-plus text-muted-foreground/60">{t("apiKey.notSet")}</span>;
}
