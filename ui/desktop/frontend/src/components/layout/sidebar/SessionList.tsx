import { memo, useMemo, useState, useCallback } from 'react'
import { useTranslation } from 'react-i18next'
import { useSessions } from '../../../hooks/use-sessions'
import { useUiStore } from '../../../stores/ui-store'
import { ConfirmDialog } from '../../common/ConfirmDialog'
import { RenameDialog } from '../../common/RenameDialog'

type SessionItem = { key: string; title: string; lastMessageAt: number }

function groupByDate(sessions: SessionItem[]) {
  const now = new Date()
  const today = new Date(now.getFullYear(), now.getMonth(), now.getDate()).getTime()
  const yesterday = today - 86400000

  const groups: { label: string; items: SessionItem[] }[] = [
    { label: 'Today', items: [] },
    { label: 'Yesterday', items: [] },
    { label: 'Older', items: [] },
  ]

  for (const s of sessions) {
    if (s.lastMessageAt >= today) groups[0].items.push(s)
    else if (s.lastMessageAt >= yesterday) groups[1].items.push(s)
    else groups[2].items.push(s)
  }

  return groups.filter((g) => g.items.length > 0)
}

export function SessionList() {
  const { t } = useTranslation('sessions')
  const { sessions, activeSessionKey, setActiveSession, deleteSession, renameSession } = useSessions()
  const activeView = useUiStore((s) => s.activeView)
  const closeSettings = useUiStore((s) => s.closeSettings)
  const [confirmKey, setConfirmKey] = useState<string | null>(null)
  const [renameKey, setRenameKey] = useState<string | null>(null)
  const renameTarget = sessions.find((s) => s.key === renameKey) ?? null
  const deleteTarget = sessions.find((s) => s.key === confirmKey) ?? null

  const groups = useMemo(() => groupByDate(sessions), [sessions])
  const handleSelect = useCallback((key: string) => {
    setActiveSession(key)
    if (activeView !== 'chat') closeSettings()
  }, [activeView, closeSettings, setActiveSession])
  const handleRename = useCallback((key: string) => setRenameKey(key), [])
  const handleDelete = useCallback((key: string) => setConfirmKey(key), [])

  if (sessions.length === 0) {
    return (
      <div className="px-3 py-6 text-center">
        <p className="text-xs text-text-muted">No conversations yet</p>
      </div>
    )
  }

  return (
    <>
      <RenameDialog
        open={!!renameTarget}
        onOpenChange={(open) => { if (!open) setRenameKey(null) }}
        title={t('detail.renameTitle')}
        description={t('detail.renameDescription')}
        value={renameTarget?.title ?? ''}
        placeholder={t('detail.renamePlaceholder')}
        confirmLabel={t('detail.confirmRename')}
        onConfirm={async (nextLabel) => {
          if (!renameTarget) return
          await renameSession(renameTarget.key, nextLabel)
          setRenameKey(null)
        }}
      />
      <ConfirmDialog
        open={!!deleteTarget}
        onOpenChange={(open) => { if (!open) setConfirmKey(null) }}
        title={t('detail.deleteTitle')}
        description={t('detail.deleteDescription')}
        confirmLabel={t('detail.delete')}
        variant="destructive"
        onConfirm={() => { if (deleteTarget) { deleteSession(deleteTarget.key); setConfirmKey(null) } }}
      />
      <div className="px-2 space-y-3">
        {groups.map((group) => (
          <div key={group.label}>
            <p className="text-[10px] uppercase tracking-wider text-text-muted px-1 mb-1">
              {group.label}
            </p>
            <div className="space-y-0.5">
              {group.items.map((session) => (
                <SessionRow
                  key={session.key}
                  session={session}
                  active={activeSessionKey === session.key}
                  onSelect={handleSelect}
                  onRename={handleRename}
                  onDelete={handleDelete}
                  renameLabel={t('detail.rename')}
                  deleteLabel={t('detail.delete')}
                />
              ))}
            </div>
          </div>
        ))}
      </div>
    </>
  )
}

const SessionRow = memo(function SessionRow({
  session,
  active,
  onSelect,
  onRename,
  onDelete,
  renameLabel,
  deleteLabel,
}: {
  session: SessionItem
  active: boolean
  onSelect: (key: string) => void
  onRename: (key: string) => void
  onDelete: (key: string) => void
  renameLabel: string
  deleteLabel: string
}) {
  return (
    <div
      className={[
        'group flex items-center rounded-lg transition-colors',
        active ? 'bg-accent/10' : 'hover:bg-surface-tertiary',
      ].join(' ')}
    >
      <button
        onClick={() => onSelect(session.key)}
        className={[
          'flex-1 min-w-0 px-2 py-2 text-left text-xs truncate',
          active ? 'text-accent font-medium' : 'text-text-secondary hover:text-text-primary',
        ].join(' ')}
      >
        {session.title}
      </button>
      <div className="flex items-center gap-0.5 pr-1 opacity-100 transition-opacity sm:opacity-0 sm:group-hover:opacity-100 sm:group-focus-within:opacity-100">
        <button
          onClick={(e) => { e.stopPropagation(); onRename(session.key) }}
          className="shrink-0 rounded p-1 text-text-muted transition-colors hover:bg-surface-secondary hover:text-text-primary"
          title={renameLabel}
          aria-label={renameLabel}
        >
          <svg className="h-3.5 w-3.5" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth={2} strokeLinecap="round" strokeLinejoin="round">
            <path d="M12 20h9" /><path d="M16.5 3.5a2.1 2.1 0 1 1 3 3L7 19l-4 1 1-4Z" />
          </svg>
        </button>
        <button
          onClick={(e) => { e.stopPropagation(); onDelete(session.key) }}
          className="shrink-0 rounded p-1 text-text-muted transition-colors hover:bg-error/10 hover:text-error"
          title={deleteLabel}
          aria-label={deleteLabel}
        >
          <svg className="h-3.5 w-3.5" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth={2} strokeLinecap="round" strokeLinejoin="round">
            <line x1="18" y1="6" x2="6" y2="18" /><line x1="6" y1="6" x2="18" y2="18" />
          </svg>
        </button>
      </div>
    </div>
  )
})
