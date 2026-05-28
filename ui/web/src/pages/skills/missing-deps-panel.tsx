import { useTranslation } from "react-i18next";
import { Link } from "react-router";
import { AlertTriangle } from "lucide-react";
import { ROUTES } from "@/lib/constants";
import type { RuntimeStatus } from "./hooks/use-runtimes";

interface MissingDepsPanelProps {
  missing: string[];
  runtimes?: RuntimeStatus | null;
}

export function MissingDepsPanel({ missing, runtimes }: MissingDepsPanelProps) {
  const { t } = useTranslation("skills");

  const runtimesReady = runtimes?.ready ?? true;
  const missingRuntimes = runtimes?.runtimes?.filter((r) => !r.available) ?? [];
  const reportOnly = missing;

  if (missing.length === 0 && runtimesReady) return null;

  return (
    <div className="space-y-3 mb-4">
      {/* Runtime prerequisites warning */}
      {!runtimesReady && (
        <div className="rounded-lg border border-red-200 bg-red-50 dark:border-red-900/50 dark:bg-red-950/30 p-4">
          <div className="flex items-start gap-3">
            <AlertTriangle className="h-4 w-4 text-red-600 dark:text-red-400 mt-0.5 shrink-0" />
            <div className="space-y-1">
              <h3 className="text-sm font-medium text-red-800 dark:text-red-200">
                {t("deps.runtimeMissing")}
              </h3>
              <p className="text-xs text-red-700 dark:text-red-300">
                {t("deps.runtimeMissingDesc")}
              </p>
              <Link
                to={ROUTES.PACKAGES}
                className="inline-flex text-xs font-medium text-red-700 underline underline-offset-4 hover:text-red-900 dark:text-red-300 dark:hover:text-red-100"
              >
                {t("deps.runtimeMissingAction")}
              </Link>
              <div className="flex flex-wrap gap-1.5 mt-2">
                {missingRuntimes.map((r) => (
                  <span
                    key={r.name}
                    className="inline-flex items-center rounded-md bg-red-100 dark:bg-red-900/40 px-2 py-0.5 text-xs font-medium text-red-700 dark:text-red-300"
                  >
                    {r.name}
                  </span>
                ))}
              </div>
            </div>
          </div>
        </div>
      )}

      {/* Missing package dependencies — report only, no runtime package install path */}
      {missing.length > 0 && runtimesReady && (
        <div className="rounded-lg border border-amber-200 bg-amber-50 dark:border-amber-900/50 dark:bg-amber-950/30 p-4">
          <h3 className="text-sm font-medium text-amber-800 dark:text-amber-200 mb-2">
            {t("deps.missingTitle")}
          </h3>
          <div className="space-y-1">
            {reportOnly.map((dep) => (
              <div key={dep} className="flex items-center justify-between gap-2 py-1 px-2 -mx-2 rounded bg-amber-100/40 dark:bg-amber-900/15">
                <span className="text-xs text-amber-700 dark:text-amber-300 font-mono">{dep}</span>
                <span className="text-[11px] px-2 py-0.5 rounded-full bg-amber-200/60 dark:bg-amber-800/40 text-amber-900 dark:text-amber-100">
                  {t("deps.reportOnly")}
                </span>
              </div>
            ))}
          </div>
        </div>
      )}
    </div>
  );
}
