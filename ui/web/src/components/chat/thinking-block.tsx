import { useState, useEffect } from "react";
import { useTranslation } from "react-i18next";
import { ChevronRight, Brain } from "lucide-react";

interface ThinkingBlockProps {
  text: string;
  isStreaming?: boolean;
}

export function ThinkingBlock({ text, isStreaming = false }: ThinkingBlockProps) {
  const { t } = useTranslation("common");
  const [expanded, setExpanded] = useState(false);

  // Streamed thinking stays visible while generating, then collapses once complete.
  useEffect(() => {
    setExpanded(isStreaming);
  }, [isStreaming]);

  return (
    <div className="overflow-hidden rounded-md border border-muted bg-muted/45 text-sm">
      <button
        type="button"
        className="flex w-full items-center gap-2 px-2.5 py-1.5 text-muted-foreground transition-colors hover:text-foreground"
        onClick={() => setExpanded((v) => !v)}
      >
        <Brain className={`h-3.5 w-3.5 shrink-0 ${isStreaming ? "text-amber-500" : ""}`} />
        <span className="text-[11px] font-medium">
          {isStreaming ? t("thinkingStreaming") : t("thinking")}
        </span>
        {isStreaming && (
          <span className="inline-block h-3 w-1.5 animate-pulse rounded-sm bg-muted-foreground/50" />
        )}
        <ChevronRight
          className={`ml-auto h-3 w-3 transition-transform ${expanded ? "rotate-90" : ""}`}
        />
      </button>
      {expanded && (
        <div className="border-t border-muted px-2.5 py-1.5">
          <pre className="max-h-64 whitespace-pre-wrap break-words font-mono text-[11px] leading-relaxed text-muted-foreground overflow-y-auto">
            {text}
            {isStreaming && (
              <span className="ml-0.5 inline-block h-3 w-1.5 animate-pulse rounded-sm bg-muted-foreground/50 align-text-bottom" />
            )}
          </pre>
        </div>
      )}
    </div>
  );
}
