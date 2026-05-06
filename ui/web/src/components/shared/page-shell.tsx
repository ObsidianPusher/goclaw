import type { ReactNode } from "react";
import { cn } from "@/lib/utils";

type PageShellWidth = "content" | "wide" | "full";

interface PageShellProps {
  children: ReactNode;
  className?: string;
  contentClassName?: string;
  width?: PageShellWidth;
}

const WIDTH_CLASSES: Record<PageShellWidth, string> = {
  content: "max-w-5xl",
  wide: "max-w-7xl",
  full: "max-w-none",
};

/**
 * Standard page frame used by the desktop/web app.
 * Keeps spacing and max-width consistent while allowing pages to opt into
 * a full-width surface for dense tables or dashboards.
 */
export function PageShell({
  children,
  className,
  contentClassName,
  width = "wide",
}: PageShellProps) {
  return (
    <div className={cn("mx-auto w-full px-4 py-4 sm:px-6 sm:py-6", WIDTH_CLASSES[width], className)}>
      <div className={cn("min-w-0", contentClassName)}>{children}</div>
    </div>
  );
}
