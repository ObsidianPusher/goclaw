import { Cpu, Trash2 } from "lucide-react";
import { useTranslation } from "react-i18next";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { cn } from "@/lib/utils";
import { getProviderReasoningDefaults } from "@/types/provider";
import type { ProviderData } from "./hooks/use-providers";
import { ProviderApiKeyBadge, getProviderTypeBadge } from "./provider-utils";

interface ProviderListRowProps {
  provider: ProviderData;
  onClick: () => void;
  onDelete?: () => void;
}

export function ProviderListRow({ provider, onClick, onDelete }: ProviderListRowProps) {
  const { t: tc } = useTranslation("common");
  const { t } = useTranslation("providers");
  const displayName = provider.display_name || provider.name;
  const typeBadge = getProviderTypeBadge(provider.provider_type);
  const subtitle = provider.display_name ? provider.name : null;
  const reasoningDefaults = getProviderReasoningDefaults(provider.settings);

  return (
    <div
      role="button"
      tabIndex={0}
      onClick={onClick}
      onKeyDown={(event) => {
        if (event.key === "Enter" || event.key === " ") {
          event.preventDefault();
          onClick();
        }
      }}
      className={cn(
        "flex w-full cursor-pointer items-center gap-3 rounded-lg border bg-card px-4 py-2.5 text-left transition-all hover:border-primary/30 hover:shadow-sm",
      )}
    >
      <div className="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg bg-primary/10 text-primary">
        <Cpu className="h-4 w-4" />
      </div>

      <div className="min-w-0 flex-1 space-y-0.5">
        <div className="flex min-w-0 items-center gap-2">
          <span className="truncate text-sm font-semibold">{displayName}</span>
          <span
            className={cn(
              "inline-block h-2 w-2 shrink-0 rounded-full",
              provider.enabled ? "bg-emerald-500" : "bg-muted-foreground/40",
            )}
          />
          {reasoningDefaults ? (
            <Badge variant="secondary" className="h-5 px-1.5 text-2xs">
              {t("list.reasoningDefault", {
                level: t(`reasoning.${reasoningDefaults.effort ?? "off"}`),
              })}
            </Badge>
          ) : null}
        </div>
        {subtitle ? (
          <div className="flex min-w-0 items-center gap-2 text-xs">
            <span className="min-w-0 flex-1 truncate text-muted-foreground">{subtitle}</span>
          </div>
        ) : null}
      </div>

      <div className="hidden shrink-0 sm:block">
        <Badge variant={typeBadge.variant} className="text-xs-plus">
          {typeBadge.label}
        </Badge>
      </div>

      <div className="hidden shrink-0 md:block">
        <ProviderApiKeyBadge provider={provider} />
      </div>

      <div className="hidden shrink-0 text-xs-plus text-muted-foreground lg:block">
        {provider.enabled ? tc("enabled") : tc("disabled")}
      </div>

      {onDelete ? (
        <Button
          variant="ghost"
          size="xs"
          className="shrink-0 text-muted-foreground hover:text-destructive"
          onClick={(event) => {
            event.stopPropagation();
            onDelete();
          }}
        >
          <Trash2 className="h-3.5 w-3.5" />
        </Button>
      ) : null}
    </div>
  );
}
