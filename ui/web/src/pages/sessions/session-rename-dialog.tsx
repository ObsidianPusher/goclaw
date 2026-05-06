import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Button } from "@/components/ui/button";

interface SessionRenameDialogProps {
  open: boolean;
  initialValue: string;
  onOpenChange: (open: boolean) => void;
  onConfirm: (value: string) => Promise<void> | void;
}

export function SessionRenameDialog({
  open,
  initialValue,
  onOpenChange,
  onConfirm,
}: SessionRenameDialogProps) {
  const { t } = useTranslation("sessions");
  const { t: tc } = useTranslation("common");
  const [value, setValue] = useState(initialValue);
  const [saving, setSaving] = useState(false);

  useEffect(() => {
    if (open) {
      setValue(initialValue);
      setSaving(false);
    }
  }, [open, initialValue]);

  const handleConfirm = async () => {
    const next = value.trim();
    setSaving(true);
    try {
      await onConfirm(next);
      onOpenChange(false);
    } finally {
      setSaving(false);
    }
  };

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>{t("detail.renameTitle")}</DialogTitle>
          <DialogDescription>{t("detail.renameDescription")}</DialogDescription>
        </DialogHeader>
        <div className="grid gap-2">
          <Input
            autoFocus
            value={value}
            onChange={(e) => setValue(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === "Enter") {
                e.preventDefault();
                void handleConfirm();
              }
            }}
            placeholder={t("detail.renamePlaceholder")}
            maxLength={500}
          />
        </div>
        <DialogFooter>
          <Button variant="outline" onClick={() => onOpenChange(false)} disabled={saving}>
            {tc("cancel")}
          </Button>
          <Button onClick={handleConfirm} disabled={saving}>
            {saving ? tc("saving", "Saving") : t("detail.confirmRename")}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
