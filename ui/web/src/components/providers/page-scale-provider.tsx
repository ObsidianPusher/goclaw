import { useLayoutEffect } from "react";
import { useUiStore } from "@/stores/use-ui-store";

const PAGE_SCALE_VAR = "--goclaw-page-scale";

function applyPageScale(scale: number) {
  const root = document.documentElement;
  root.style.setProperty(PAGE_SCALE_VAR, `${scale / 100}`);
}

export function PageScaleProvider({ children }: { children: React.ReactNode }) {
  const pageScale = useUiStore((s) => s.pageScale);

  useLayoutEffect(() => {
    applyPageScale(pageScale);
  }, [pageScale]);

  return <>{children}</>;
}
