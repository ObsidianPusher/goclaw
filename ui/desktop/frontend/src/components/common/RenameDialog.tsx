import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'

interface RenameDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  title: string
  description: string
  value: string
  placeholder?: string
  confirmLabel?: string
  cancelLabel?: string
  loading?: boolean
  onConfirm: (value: string) => void | Promise<void>
}

export function RenameDialog({
  open,
  onOpenChange,
  title,
  description,
  value,
  placeholder,
  confirmLabel,
  cancelLabel,
  loading,
  onConfirm,
}: RenameDialogProps) {
  const { t } = useTranslation('common')
  const resolvedConfirmLabel = confirmLabel ?? t('save')
  const resolvedCancelLabel = cancelLabel ?? t('cancel')
  const [inputValue, setInputValue] = useState(value)

  useEffect(() => {
    if (open) setInputValue(value)
  }, [open, value])

  if (!open) return null

  const trimmed = inputValue.trim()

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/40 backdrop-blur-sm px-4">
      <div className="w-full max-w-sm space-y-4 rounded-xl border border-border bg-surface-secondary p-5 shadow-xl">
        <div className="space-y-1.5">
          <h3 className="text-sm font-semibold text-text-primary">{title}</h3>
          <p className="text-xs text-text-muted">{description}</p>
        </div>
        <div>
          <input
            value={inputValue}
            onChange={(e) => setInputValue(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === 'Enter') {
                e.preventDefault()
                if (trimmed && !loading) void onConfirm(trimmed)
              }
            }}
            placeholder={placeholder ?? value}
            autoFocus
            className="w-full rounded-lg border border-border bg-surface-tertiary px-3 py-2 text-base text-text-primary placeholder:text-text-muted focus:outline-none focus:ring-1 focus:ring-accent md:text-sm"
            maxLength={500}
            aria-label={title}
          />
        </div>
        <div className="flex justify-end gap-2">
          <button
            onClick={() => onOpenChange(false)}
            disabled={loading}
            className="rounded-lg border border-border px-3 py-1.5 text-xs text-text-secondary transition-colors hover:bg-surface-tertiary disabled:opacity-50"
          >
            {resolvedCancelLabel}
          </button>
          <button
            onClick={() => { if (trimmed && !loading) void onConfirm(trimmed) }}
            disabled={!trimmed || loading}
            className="rounded-lg bg-accent px-3 py-1.5 text-xs text-white transition-colors hover:bg-accent-hover disabled:opacity-50"
          >
            {loading ? '...' : resolvedConfirmLabel}
          </button>
        </div>
      </div>
    </div>
  )
}
