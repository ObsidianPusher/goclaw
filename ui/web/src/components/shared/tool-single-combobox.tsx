import { useMemo, useState, useRef } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import { ChevronDownIcon } from "lucide-react";
import { cn } from "@/lib/utils";
import { useAnchoredDropdownStyle } from "@/hooks/use-anchored-dropdown-style";
import { useBuiltinTools } from "@/pages/builtin-tools/hooks/use-builtin-tools";
import { usePortalDropdownClose } from "@/hooks/use-portal-dropdown-close";

interface ToolSingleComboboxProps {
  value: string;
  onChange: (value: string) => void;
  /** Fires only when selecting from dropdown (not on typing) */
  onToolSelect?: (toolName: string) => void;
  placeholder?: string;
  className?: string;
}

interface ToolOption {
  name: string;
  displayName: string;
}

export function ToolSingleCombobox({
  value,
  onChange,
  onToolSelect,
  placeholder,
  className,
}: ToolSingleComboboxProps) {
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

  // When value changes externally, sync the search field
  const displayValue = open ? search : value;

  const allTools = useMemo<ToolOption[]>(() => {
    return builtinTools.map((t) => ({
      name: t.name,
      displayName: t.display_name || t.name,
    }));
  }, [builtinTools]);

  const filtered = useMemo(() => {
    const q = (open ? search : "").toLowerCase();
    return allTools.filter(
      (t) => !q || t.name.toLowerCase().includes(q) || t.displayName.toLowerCase().includes(q),
    );
  }, [allTools, search, open]);

  usePortalDropdownClose({
    open,
    onClose: () => setOpen(false),
    ignore: [containerRef, dropdownRef],
  });

  const selectTool = (name: string) => {
    onChange(name);
    onToolSelect?.(name);
    setSearch("");
    setOpen(false);
  };

  const handleKeyDown = (e: React.KeyboardEvent<HTMLInputElement>) => {
    if (e.key === "Enter") {
      e.preventDefault();
      const trimmed = search.trim();
      if (trimmed) {
        onChange(trimmed);
        // Check if it matches a known tool for template fill
        const match = allTools.find((t) => t.name === trimmed);
        if (match) onToolSelect?.(trimmed);
      }
      setSearch("");
      setOpen(false);
    }
  };

  const handleFocus = () => {
    setSearch(value);
    setOpen(true);
  };

  const handleBlur = () => {
    // Commit typed value on blur if changed
    if (search.trim() && search.trim() !== value) {
      onChange(search.trim());
    }
  };

  return (
    <div ref={containerRef} className={cn("relative", className)}>
      <div
        className={cn(
          "border-input dark:bg-input/30 flex min-h-11 items-center gap-1 rounded-md border bg-transparent px-2.5 py-1.5 text-base shadow-xs transition-[color,box-shadow] sm:min-h-9 sm:px-2 sm:py-1 sm:text-sm",
          "focus-within:border-ring focus-within:ring-ring/50 focus-within:ring-2",
        )}
        onClick={() => inputRef.current?.focus()}
      >
        <input
          ref={inputRef}
          value={displayValue}
          onChange={(e) => {
            setSearch(e.target.value);
            if (!open) setOpen(true);
          }}
          onFocus={handleFocus}
          onBlur={handleBlur}
          onKeyDown={handleKeyDown}
          placeholder={placeholder ?? t("selectOrTypeTools")}
          className="placeholder:text-muted-foreground min-w-[96px] flex-1 bg-transparent py-0.5 text-base font-mono outline-none sm:text-sm"
        />
        <ChevronDownIcon
          className="text-muted-foreground size-4 shrink-0 cursor-pointer opacity-50"
          onMouseDown={(e) => e.preventDefault()}
          onClick={() => {
            if (open) {
              setOpen(false);
            } else {
              setSearch(value);
              setOpen(true);
              inputRef.current?.focus();
            }
          }}
        />
      </div>
      {open && filtered.length > 0 && createPortal(
        <div
          ref={dropdownRef}
          style={dropdownStyle}
          className="bg-popover text-popover-foreground pointer-events-auto max-h-[min(24rem,calc(100dvh-8rem))] overflow-y-auto overscroll-contain rounded-xl border p-1.5 shadow-lg"
        >
          <div className="text-muted-foreground px-2 py-1 text-2xs font-semibold uppercase tracking-wider">
            {t("builtinTools")}
          </div>
          {filtered.map((tool) => (
            <button
              key={tool.name}
              type="button"
              onMouseDown={(e) => e.preventDefault()}
              onClick={() => selectTool(tool.name)}
              className={cn(
                "hover:bg-accent hover:text-accent-foreground flex min-h-11 w-full cursor-pointer items-center gap-2 rounded-lg px-3 py-2.5 text-base outline-none select-none sm:min-h-9 sm:px-2 sm:py-1.5 sm:text-sm",
                tool.name === value && "bg-accent/50",
              )}
            >
              <span className="truncate">{tool.displayName}</span>
              <code className="text-muted-foreground text-2xs">{tool.name}</code>
            </button>
          ))}
        </div>,
        document.body,
      )}
    </div>
  );
}
