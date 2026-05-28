import { useTranslation } from 'react-i18next'
import type { MemoryConfig } from '../../types/agent'

interface MemorySectionProps {
  config: MemoryConfig | null | undefined
  onChange: (config: MemoryConfig | null) => void
}

  const defaults: Required<MemoryConfig> = {
    enabled: false,
    auto_inject_enabled: true,
    auto_inject_threshold: 0.3,
    auto_inject_max_tokens: 200,
    embedding_provider: '',
    embedding_model: '',
    max_results: 5,
    max_chunk_len: 512,
    chunk_overlap: 50,
  min_score: 0.3,
}

export function MemorySection({ config, onChange }: MemorySectionProps) {
  const { t } = useTranslation('agents')
  const enabled = config?.enabled ?? false

  const update = (field: keyof MemoryConfig, value: unknown) => {
    onChange({ ...defaults, ...config, [field]: value })
  }

  return (
    <div className="space-y-4">
      <div className="flex items-center justify-between">
        <div>
          <h3 className="text-sm font-semibold text-text-primary">Memory</h3>
          <p className="text-[11px] text-text-muted">FTS5-based long-term memory for this agent</p>
        </div>
        <label className="relative inline-flex items-center cursor-pointer">
          <input
            type="checkbox"
            checked={enabled}
            onChange={(e) => {
              if (e.target.checked) {
                onChange({ ...defaults, ...config, enabled: true })
              } else {
                onChange(null)
              }
            }}
            className="sr-only peer"
          />
          <div className="w-9 h-5 bg-surface-tertiary peer-focus:ring-1 peer-focus:ring-accent rounded-full peer peer-checked:after:translate-x-full peer-checked:after:border-white after:content-[''] after:absolute after:top-[2px] after:start-[2px] after:bg-white after:border-border after:border after:rounded-full after:h-4 after:w-4 after:transition-all peer-checked:bg-accent" />
        </label>
      </div>

      {enabled && (
        <div className="rounded-lg border border-border p-3 space-y-4">
          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
            <NumberField
              label="Auto Inject Threshold"
              hint="Minimum relevance score before memory is injected"
              value={config?.auto_inject_threshold ?? defaults.auto_inject_threshold}
              onChange={(v) => update('auto_inject_threshold', v)}
              step={0.01}
            />
            <NumberField
              label="Auto Inject Max Tokens"
              hint="Maximum tokens reserved for injected memory context"
              value={config?.auto_inject_max_tokens ?? defaults.auto_inject_max_tokens}
              onChange={(v) => update('auto_inject_max_tokens', v)}
            />
          </div>
          {/* Search results */}
          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
            <NumberField
              label="Max Results"
              hint="Number of memory chunks to retrieve"
              value={config?.max_results ?? defaults.max_results}
              onChange={(v) => update('max_results', v)}
            />
            <NumberField
              label="Min Score"
              hint="Minimum relevance threshold (0-1)"
              value={config?.min_score ?? defaults.min_score}
              onChange={(v) => update('min_score', v)}
              step={0.05}
            />
          </div>

          {/* Chunking */}
          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
            <NumberField
              label="Max Chunk Length"
              hint="Characters per memory chunk"
              value={config?.max_chunk_len ?? defaults.max_chunk_len}
              onChange={(v) => update('max_chunk_len', v)}
            />
            <NumberField
              label="Chunk Overlap"
              hint="Overlap between adjacent chunks"
              value={config?.chunk_overlap ?? defaults.chunk_overlap}
              onChange={(v) => update('chunk_overlap', v)}
            />
          </div>

          <div className="rounded-md border border-dashed border-border/70 bg-surface-tertiary/40 px-3 py-2 text-xs text-text-muted">
            <span className="mr-2 inline-flex items-center rounded-full border border-border/70 bg-surface px-2 py-0.5 text-[10px] font-medium text-text-secondary">
              FTS5
            </span>
            {t('configSections.memory.ftsOnly', 'FTS5 full-text search is used. Vector weights and embedding configuration are disabled.')}
          </div>
        </div>
      )}

      {!enabled && (
        <p className="text-[11px] text-text-muted italic">Using global defaults</p>
      )}
    </div>
  )
}

function NumberField({ label, hint, value, onChange, step }: {
  label: string; hint: string; value: number
  onChange: (v: number) => void; step?: number
}) {
  return (
    <div className="space-y-1">
      <label className="text-xs font-medium text-text-secondary">{label}</label>
      <input
        type="number"
        value={value}
        step={step}
        onChange={(e) => onChange(Number(e.target.value) || 0)}
        className="w-full bg-surface-tertiary border border-border rounded-lg px-3 py-2 text-base md:text-sm text-text-primary focus:outline-none focus:ring-1 focus:ring-accent"
      />
      <p className="text-[10px] text-text-muted">{hint}</p>
    </div>
  )
}
