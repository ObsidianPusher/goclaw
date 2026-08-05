import { useEffect } from "react";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { useTranslation } from "react-i18next";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { Loader2 } from "lucide-react";
import { slugify } from "@/lib/slug";
import { PROVIDER_TYPES, getProviderTypeInfo } from "@/constants/providers";
import { ProviderStandardFormFields } from "./provider-standard-form-fields";
import type { ProviderData, ProviderInput } from "./hooks/use-providers";
import { providerCreateSchema, type ProviderCreateFormData } from "@/schemas/provider.schema";
import { buildProviderSettingsWithWireAPI } from "@/types/provider";

interface ProviderFormDialogProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onSubmit: (data: ProviderInput) => Promise<unknown>;
  existingProviders?: ProviderData[];
}

const defaultValues: ProviderCreateFormData = {
  name: "",
  displayName: "",
  providerType: "openai_compat",
  apiBase: "https://api.openai.com/v1",
  apiKey: "",
  wireApi: "chat_completions",
  enabled: true,
};

export function ProviderFormDialog({ open, onOpenChange, onSubmit }: ProviderFormDialogProps) {
  const { t } = useTranslation("providers");
  const form = useForm<ProviderCreateFormData>({
    resolver: zodResolver(providerCreateSchema),
    mode: "onChange",
    defaultValues,
  });

  const { register, control, handleSubmit, watch, setValue, reset, formState: { errors, isSubmitting } } = form;
  const providerType = watch("providerType");
  const name = watch("name");

  useEffect(() => {
    if (open) {
      reset(defaultValues);
    }
  }, [open, reset]);

  const handleProviderTypeChange = (value: ProviderCreateFormData["providerType"]) => {
    setValue("providerType", value, { shouldValidate: true });
    const preset = getProviderTypeInfo(value);
    setValue("apiBase", preset?.apiBase ?? "", { shouldValidate: true });
    if (value !== "openai_compat") {
      setValue("wireApi", "chat_completions", { shouldValidate: true });
    }
  };

  const onFormSubmit = async (data: ProviderCreateFormData) => {
    const payload: ProviderInput = {
      name: data.name,
      display_name: data.displayName || undefined,
      provider_type: data.providerType,
      api_base: data.apiBase?.trim() || undefined,
      api_key: data.apiKey?.trim() || undefined,
      enabled: data.enabled,
    };
    if (data.providerType === "openai_compat") {
      payload.settings = buildProviderSettingsWithWireAPI(undefined, data.wireApi ?? "chat_completions");
    }
    await onSubmit(payload);
    onOpenChange(false);
  };

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="flex max-h-[85vh] flex-col">
        <DialogHeader>
          <DialogTitle>{t("form.createTitle")}</DialogTitle>
          <DialogDescription>{t("form.configure")}</DialogDescription>
        </DialogHeader>

        <div className="-mx-4 min-h-0 space-y-4 overflow-y-auto px-4 py-4 sm:-mx-6 sm:px-6">
          <div className="space-y-2">
            <Label>{t("form.providerType")}</Label>
            <Select value={providerType} onValueChange={handleProviderTypeChange}>
              <SelectTrigger>
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                {PROVIDER_TYPES.map((pt) => (
                  <SelectItem key={pt.value} value={pt.value}>
                    {pt.label}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </div>

          <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
            <div className="space-y-2">
              <Label htmlFor="name">{t("form.name")}</Label>
              <Input
                id="name"
                {...register("name")}
                onChange={(event) => setValue("name", slugify(event.target.value), { shouldValidate: true })}
                placeholder={t("form.namePlaceholder")}
                className="text-base md:text-sm"
              />
              {errors.name ? (
                <p className="text-xs text-destructive">{errors.name.message}</p>
              ) : (
                <p className="text-xs text-muted-foreground">{t("form.nameHint")}</p>
              )}
            </div>

            <div className="space-y-2">
              <Label htmlFor="displayName">{t("form.displayName")}</Label>
              <Input
                id="displayName"
                {...register("displayName")}
                placeholder={t("form.displayNamePlaceholder")}
                className="text-base md:text-sm"
              />
            </div>
          </div>

          <ProviderStandardFormFields
            register={register}
            errors={errors}
            providerType={providerType}
            control={control}
          />
        </div>

        <DialogFooter>
          <Button variant="outline" onClick={() => onOpenChange(false)} disabled={isSubmitting}>
            {t("form.cancel")}
          </Button>
          <Button
            onClick={handleSubmit(onFormSubmit, (fieldErrors) => {
              const first = Object.values(fieldErrors)[0];
              if (first?.message) form.setError("root", { message: first.message });
            })}
            disabled={!name || !!errors.name || isSubmitting}
            className="gap-1"
          >
            {isSubmitting && <Loader2 className="h-3.5 w-3.5 animate-spin" />}
            {isSubmitting ? t("form.creating") : t("form.create")}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
