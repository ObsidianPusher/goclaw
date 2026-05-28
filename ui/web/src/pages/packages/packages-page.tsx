import { useTranslation } from "react-i18next";
import { RefreshCw, CheckCircle2, XCircle, AlertTriangle } from "lucide-react";
import { PageHeader } from "@/components/shared/page-header";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { usePackages } from "./hooks/use-packages";
import { usePackageRuntimes } from "./hooks/use-package-runtimes";
import { GitHubBinariesSection } from "./github-binaries-section";

export function PackagesPage() {
  const { t } = useTranslation("packages");
  const { packages, loading, refresh, installPackage, uninstallPackage } = usePackages();
  const { runtimes, loading: runtimesLoading, refresh: refreshRuntimes } = usePackageRuntimes();
  const hasMissingRuntimes = (runtimes?.runtimes?.some((rt) => !rt.available)) ?? false;

  return (
    <div className="p-4 sm:p-6 space-y-6">
      <PageHeader
        title={t("title")}
        description={t("description")}
        actions={
          <Button
            variant="outline"
            size="sm"
            onClick={() => { refresh(); refreshRuntimes(); }}
            disabled={loading || runtimesLoading}
          >
            <RefreshCw className={`mr-2 h-4 w-4 ${loading || runtimesLoading ? "animate-spin" : ""}`} />
            {t("actions.refresh", { defaultValue: "Refresh" })}
          </Button>
        }
      />

      {/* Runtimes Section */}
      <section className="space-y-3">
        <h2 className="text-lg font-medium mb-3">{t("runtimes.title")}</h2>
        <Alert className="border-sky-200/70 bg-sky-50/70 text-sky-950 dark:border-sky-900/50 dark:bg-sky-950/20 dark:text-sky-100">
          <AlertTriangle className="h-4 w-4 text-sky-600 dark:text-sky-300" />
          <AlertTitle className="text-sky-900 dark:text-sky-100">
            {t("runtimes.scopeTitle")}
          </AlertTitle>
          <AlertDescription className="text-xs text-sky-800 dark:text-sky-200">
            <p>{t("runtimes.scopeDesc")}</p>
            {hasMissingRuntimes && <p>{t("runtimes.minimalImageHint")}</p>}
          </AlertDescription>
        </Alert>
        <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-3">
          {runtimes?.runtimes?.map((rt) => (
            <div
              key={rt.name}
              className={`rounded-lg border p-3 ${
                rt.available
                  ? "border-green-200 bg-green-50 dark:border-green-900/50 dark:bg-green-950/20"
                  : "border-red-200 bg-red-50 dark:border-red-900/50 dark:bg-red-950/20"
              }`}
            >
              <div className="flex items-center justify-between">
                <span className="text-sm font-medium">{rt.name}</span>
                {rt.available ? (
                  <CheckCircle2 className="h-4 w-4 text-green-600 dark:text-green-400" />
                ) : (
                  <XCircle className="h-4 w-4 text-red-600 dark:text-red-400" />
                )}
              </div>
              {rt.version && (
                <p className="text-xs text-muted-foreground mt-1 font-mono truncate">{rt.version}</p>
              )}
              {rt.name === "github-bin" && rt.available && (
                <p className="text-xs text-muted-foreground mt-1">
                  {t("runtimes.githubBinNote")}
                </p>
              )}
              {!rt.available && (
                <p className="text-xs text-red-600 dark:text-red-400 mt-1">{t("runtimes.missingInContainer")}</p>
              )}
            </div>
          ))}
        </div>
      </section>

      {/* Package Sections */}
      <GitHubBinariesSection
        packages={packages?.github}
        onInstall={(pkg) => installPackage(pkg, t)}
        onUninstall={(pkg) => uninstallPackage(pkg, t)}
      />
    </div>
  );
}
