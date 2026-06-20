import { useLayoutEffect, useState, type CSSProperties, type RefObject } from "react";

interface UseAnchoredDropdownStyleOptions {
  open: boolean;
  triggerRef: RefObject<HTMLElement | null>;
  portalRef?: RefObject<HTMLElement | null>;
  gap?: number;
  viewportPadding?: number;
  mobileBreakpoint?: number;
  mobileMinWidth?: number;
  maxHeight?: number;
  zIndex?: number;
}

function clamp(value: number, min: number, max: number): number {
  return Math.min(Math.max(value, min), max);
}

/**
 * Compute a stable dropdown style anchored to a trigger element.
 *
 * - Uses fixed positioning by default.
 * - Supports rendering inside a portal container with absolute positioning.
 * - Expands touch targets on narrow screens by keeping the popup wide enough
 *   to be usable without making it overflow the viewport.
 */
export function useAnchoredDropdownStyle({
  open,
  triggerRef,
  portalRef,
  gap = 6,
  viewportPadding = 8,
  mobileBreakpoint = 640,
  mobileMinWidth = 320,
  maxHeight = 384,
  zIndex = 9999,
}: UseAnchoredDropdownStyleOptions): CSSProperties {
  const [style, setStyle] = useState<CSSProperties>({});

  useLayoutEffect(() => {
    if (!open || !triggerRef.current) return;

    let frame = 0;
    const update = () => {
      cancelAnimationFrame(frame);
      frame = requestAnimationFrame(() => {
        const triggerEl = triggerRef.current;
        if (!triggerEl) return;

        const triggerRect = triggerEl.getBoundingClientRect();
        const portalEl = portalRef?.current ?? null;
        const portalRect = portalEl?.getBoundingClientRect();
        const isPortal = portalRect != null;
        const isMobile = window.innerWidth < mobileBreakpoint;

        const viewportWidth = isPortal ? portalRect!.width : window.innerWidth;
        const viewportHeight = isPortal ? portalRect!.height : window.innerHeight;
        const contentHeight = isPortal
          ? Math.max(portalEl?.scrollHeight ?? 0, portalRect!.height)
          : window.innerHeight;
        const contentWidth = viewportWidth;
        const scrollLeft = portalEl?.scrollLeft ?? 0;
        const scrollTop = portalEl?.scrollTop ?? 0;

        const triggerLeft = isPortal
          ? triggerRect.left - portalRect!.left + scrollLeft
          : triggerRect.left;
        const triggerTop = isPortal
          ? triggerRect.top - portalRect!.top + scrollTop
          : triggerRect.top;
        const triggerBottom = isPortal
          ? triggerRect.bottom - portalRect!.top + scrollTop
          : triggerRect.bottom;

        const availableWidth = Math.max(0, contentWidth - viewportPadding * 2);
        const desiredWidth = isMobile
          ? Math.max(triggerRect.width, mobileMinWidth)
          : triggerRect.width;
        const width = Math.min(desiredWidth, availableWidth);
        const leftMax = Math.max(viewportPadding, contentWidth - width - viewportPadding);
        const left = isMobile ? viewportPadding : clamp(triggerLeft, viewportPadding, leftMax);

        const dropdownMaxHeight = Math.max(
          160,
          Math.min(maxHeight, viewportHeight - viewportPadding * 2),
        );
        const spaceBelow = viewportHeight - triggerRect.bottom;
        const flipUp = spaceBelow < dropdownMaxHeight && triggerRect.top > dropdownMaxHeight;

        const common: CSSProperties = {
          position: isPortal ? "absolute" : "fixed",
          left,
          width,
          maxWidth: availableWidth,
          maxHeight: dropdownMaxHeight,
          zIndex,
        };

        setStyle(
          flipUp
            ? {
                ...common,
                bottom: isPortal
                  ? contentHeight - triggerTop + gap
                  : window.innerHeight - triggerRect.top + gap,
              }
            : {
                ...common,
                top: isPortal ? triggerBottom + gap : triggerRect.bottom + gap,
              },
        );
      });
    };

    update();
    window.addEventListener("resize", update);
    window.addEventListener("scroll", update, true);
    window.visualViewport?.addEventListener("resize", update);
    window.visualViewport?.addEventListener("scroll", update);
    return () => {
      cancelAnimationFrame(frame);
      window.removeEventListener("resize", update);
      window.removeEventListener("scroll", update, true);
      window.visualViewport?.removeEventListener("resize", update);
      window.visualViewport?.removeEventListener("scroll", update);
    };
  }, [open, triggerRef, portalRef, gap, viewportPadding, mobileBreakpoint, mobileMinWidth, maxHeight, zIndex]);

  return style;
}
