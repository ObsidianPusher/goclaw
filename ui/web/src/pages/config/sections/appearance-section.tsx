import { useEffect, useState } from "react";
import { RotateCcw } from "lucide-react";
import { useTranslation } from "react-i18next";
import { Button } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Slider } from "@/components/ui/slider";
import { useUiStore, DEFAULT_PAGE_SCALE, MIN_PAGE_SCALE, MAX_PAGE_SCALE, PAGE_SCALE_STEP } from "@/stores/use-ui-store";

export function AppearanceSection() {
  const { t } = useTranslation("config");
  const pageScale = useUiStore((s) => s.pageScale);
  const setPageScale = useUiStore((s) => s.setPageScale);
  const [draft, setDraft] = useState(pageScale);

  useEffect(() => {
    setDraft(pageScale);
  }, [pageScale]);

  const handleChange = (value: number[]) => {
    const next = value[0] ?? DEFAULT_PAGE_SCALE;
    setDraft(next);
    setPageScale(next);
  };

  const reset = () => setPageScale(DEFAULT_PAGE_SCALE);

  return (
    <Card>
      <CardHeader className="pb-3">
        <div className="flex flex-col gap-2 sm:flex-row sm:items-start sm:justify-between">
          <div className="space-y-1">
            <CardTitle className="text-base">{t("appearance.title")}</CardTitle>
            <CardDescription>{t("appearance.description")}</CardDescription>
          </div>
          <Badge variant="outline" className="w-fit font-mono text-xs">
            {draft}%
          </Badge>
        </div>
      </CardHeader>
      <CardContent className="space-y-4">
        <div className="space-y-3">
          <div className="flex items-center justify-between text-sm text-muted-foreground">
            <span>{t("appearance.scaleLabel")}</span>
            <span>{t("appearance.scaleHint", { min: MIN_PAGE_SCALE, max: MAX_PAGE_SCALE, step: PAGE_SCALE_STEP })}</span>
          </div>
          <Slider
            value={[draft]}
            min={MIN_PAGE_SCALE}
            max={MAX_PAGE_SCALE}
            step={PAGE_SCALE_STEP}
            onValueChange={handleChange}
            aria-label={t("appearance.scaleLabel")}
          />
          <div className="flex items-center justify-between text-xs text-muted-foreground">
            <span>{MIN_PAGE_SCALE}%</span>
            <span>{MAX_PAGE_SCALE}%</span>
          </div>
        </div>

        <div className="flex flex-col gap-2 sm:flex-row sm:items-center sm:justify-between">
          <p className="text-sm text-muted-foreground">{t("appearance.previewNote")}</p>
          <Button variant="outline" size="sm" onClick={reset} className="gap-1.5">
            <RotateCcw className="h-3.5 w-3.5" />
            {t("appearance.reset")}
          </Button>
        </div>
      </CardContent>
    </Card>
  );
}
