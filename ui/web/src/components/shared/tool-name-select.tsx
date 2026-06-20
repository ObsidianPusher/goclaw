import { useMemo, useState, useRef } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import { X, ChevronDownIcon } from "lucide-react";
import { cn } from "@/lib/utils";
import { useAnchoredDropdownStyle } from "@/hooks/use-anchored-dropdown-style";
import { useBuiltinTools } from "@/pages/builtin-tools/hooks/use-builtin-tools";
import { usePortalDropdownClose } from "@/hooks/use-portal-dropdown-close";

interface ToolNameSelectProps {
  value: string[];
  onChange: (value: string[]) => void;
  placeholder?: string;
  className?: string;
}

interface ToolOption {
  name: string;
  displayName: string;
  group: "built-in";
}

export function ToolNameSelect({
  value,
  onChange,
  placeholder,
  className,
}: ToolNameSelectProps) {
  const { t } = useTranslation("common");
  const { tools: builtinTools } = useBuiltinTools();
  const [open, setOpen] = useState(false);
  const [search, setSearch] = useState("");
  const containerRef = useRef<HTMLDivElement>(null);
  const inputRef = useRef<HTMLInputElement>(null);
  const dropdownRef = useRef<HTMLDivElement>(null);
  const dropdownStyle = useAnchoredDropdownStyle({
    open,
    triggerRef: containerRef,
    viewportPadding: 8,
    mobileMinWidth: 320,
    maxHeight: 384,
  });

  const allTools = useMemo<ToolOption[]>(() => {
    return builtinTools.map((t) => ({
      name: t.name,
      displayName: t.display_name || t.name,
      group: "built-in" as const,
    }));
  }, [builtinTools]);

  const filtered = useMemo(() => {
    const q = search.toLowerCase();
    return allTools
      .filter((t) => !value.includes(t.name))
      .filter((t) => !q || t.name.toLowerCase().includes(q) || t.displayName.toLowerCase().includes(q));
  }, [allTools, value, search]);

  const grouped = useMemo(() => {
    return { builtin: filtered };
  }, [filtered]);

  usePortalDropdownClose({
    open,
    onClose: () => setOpen(false),
    ignore: [containerRef, dropdownRef],
  });

  const addTool = (name: string) => {
    if (!value.includes(name)) {
      onChange([...value, name]);
    }
    setSearch("");
    inputRef.current?.focus();
  };

  const removeTool = (name: string) => {
    onChange(value.filter((v) => v !== name));
  };

  const handleKeyDown = (e: React.KeyboardEvent<HTMLInputElement>) => {
    if (e.key === "Enter" || e.key === ",") {
      e.preventDefault();
      const trimmed = search.trim().replace(/,$/, "");
      if (trimmed) {
        addTool(trimmed);
      }
    }
    if (e.key === "Backspace" && !search && value.length > 0) {
      removeTool(value[value.length - 1]!);
    }
  };

  return (
    <div ref={containerRef} className={cn("relative", className)}>
      <div
        className={cn(
          "border-input dark:bg-input/30 flex min-h-11 flex-wrap items-center gap-1 rounded-md border bg-transparent px-2.5 py-1.5 text-base shadow-xs transition-[color,box-shadow] sm:min-h-9 sm:px-2 sm:py-1 sm:text-sm",
          "focus-within:border-ring focus-within:ring-ring/50 focus-within:ring-2",
        )}
        onClick={() => inputRef.current?.focus()}
      >
        {value.map((name) => (
          <span
            key={name}
            className="bg-secondary text-secondary-foreground inline-flex items-center gap-0.5 rounded px-1.5 py-0.5 text-xs"
          >
            {name}
            <button
              type="button"
              className="hover:text-destructive ml-0.5"
              onClick={(e) => { e.stopPropagation(); removeTool(name); }}
            >
              <X className="h-3 w-3" />
            </button>
          </span>
        ))}
        <input
          ref={inputRef}
          value={search}
          onChange={(e) => {
            setSearch(e.target.value);
            if (!open) setOpen(true);
          }}
          onFocus={() => setOpen(true)}
          onKeyDown={handleKeyDown}
          placeholder={value.length === 0 ? (placeholder ?? t("selectOrTypeTools")) : ""}
          className="placeholder:text-muted-foreground min-w-[96px] flex-1 bg-transparent py-0.5 text-base outline-none sm:text-sm"
        />
        <ChevronDownIcon
          className="text-muted-foreground size-4 shrink-0 cursor-pointer opacity-50"
          onClick={() => setOpen(!open)}
        />
      </div>
      {open && grouped.builtin.length > 0 && createPortal(
        <div
          ref={dropdownRef}
          style={dropdownStyle}
          className="bg-popover text-popover-foreground pointer-events-auto max-h-[min(24rem,calc(100dvh-8rem))] overflow-y-auto overscroll-contain rounded-xl border p-1.5 shadow-lg"
        >
          {grouped.builtin.length > 0 && (
            <>
              <div className="text-muted-foreground px-2 py-1 text-2xs font-semibold uppercase tracking-wider">
                {t("builtinTools")}
              </div>
              {grouped.builtin.map((t) => (
                <button
                  key={t.name}
                  type="button"
                  onMouseDown={(e) => e.preventDefault()}
                  onClick={() => addTool(t.name)}
                  className="hover:bg-accent hover:text-accent-foreground flex min-h-11 w-full cursor-pointer items-center gap-2 rounded-lg px-3 py-2.5 text-base outline-none select-none sm:min-h-9 sm:px-2 sm:py-1.5 sm:text-sm"
                >
                  <span className="truncate">{t.displayName}</span>
                  <code className="text-muted-foreground text-2xs">{t.name}</code>
                </button>
              ))}
            </>
          )}
        </div>,
        document.body,
      )}
    </div>
  );
}
