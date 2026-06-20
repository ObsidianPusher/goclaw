import { memo, useMemo, useState, useCallback } from 'react'
import { useTranslation } from 'react-i18next'
import { useSessions } from '../../../hooks/use-sessions'
import { useUiStore } from '../../../stores/ui-store'
import { ConfirmDialog } from '../../common/ConfirmDialog'
import { RenameDialog } from '../../common/RenameDialog'
import { getSessionGroups, getSessionDisplayTitle, isSessionPinned } from '../../../../../../shared/src/session-listing'

type SessionItem = {
  key: string
  updated: string | number | Date
  created: string | number | Date
  messageCount: number
  label?: string
  metadata?: Record<string, string>
}

function groupSessions(sessions: SessionItem[]) {
  return getSessionGroups(sessions, {
    pinned: '置顶',
    today: '今天',
    yesterday: '昨天',
    last7Days: '7 天内',
    last30Days: '30 天内',
    older: '更早',
  }, new Date())
}

export function SessionList() {
  const { t } = useTranslation('sessions')
  const { sessions, activeSessionKey, setActiveSession, deleteSession, renameSession, togglePinned } = useSessions()
  const activeView = useUiStore((s) => s.activeView)
  const closeSettings = useUiStore((s) => s.closeSettings)
  const [confirmKey, setConfirmKey] = useState<string | null>(null)
  const [renameKey, setRenameKey] = useState<string | null>(null)
  const renameTarget = sessions.find((s) => s.key === renameKey) ?? null
  const deleteTarget = sessions.find((s) => s.key === confirmKey) ?? null

  const groups = useMemo(() => groupSessions(sessions), [sessions])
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
          <div key={group.key} className="space-y-1">
            <p className="px-1 mb-1 text-[10px] uppercase tracking-wider text-text-muted">
              {group.label}
            </p>
            <div className="space-y-1">
              {group.items.map((session) => (
                <SessionRow
                  key={session.key}
                  session={session}
                  active={activeSessionKey === session.key}
                  onSelect={handleSelect}
                  onRename={handleRename}
                  onDelete={handleDelete}
                  onTogglePin={togglePinned}
                  renameLabel={t('detail.rename')}
                  deleteLabel={t('detail.delete')}
                  pinLabel={t('menu.pin')}
                  unpinLabel={t('menu.unpin')}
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
  onTogglePin,
  renameLabel,
  deleteLabel,
  pinLabel,
  unpinLabel,
}: {
  session: SessionItem
  active: boolean
  onSelect: (key: string) => void
  onRename: (key: string) => void
  onDelete: (key: string) => void
  onTogglePin: (key: string, pinned: boolean) => void
  renameLabel: string
  deleteLabel: string
  pinLabel: string
  unpinLabel: string
}) {
  const pinned = isSessionPinned(session)
  const label = getSessionDisplayTitle(session, session.key)

  return (
    <div
      className={[
        'group flex items-stretch gap-1.5 rounded-xl border px-2 py-2 transition-colors',
        active ? 'border-accent/30 bg-accent/10' : 'border-transparent hover:bg-surface-tertiary',
      ].join(' ')}
    >
      <button
        onClick={() => onSelect(session.key)}
        className={[
          'flex min-w-0 flex-1 items-center gap-2 rounded-lg px-1 py-0.5 text-left',
          active ? 'text-accent' : 'text-text-secondary hover:text-text-primary',
        ].join(' ')}
      >
        <span className="flex h-7 w-7 shrink-0 items-center justify-center rounded-full bg-surface-secondary text-text-muted">
          {pinned ? <PinnedIcon /> : <span className="h-2 w-2 rounded-full bg-current opacity-50" />}
        </span>
        <span className="min-w-0 flex-1">
          <span className="block truncate text-xs font-medium">{label}</span>
          <span className="block truncate text-[11px] text-text-muted">
            {session.messageCount} messages
          </span>
        </span>
      </button>
      <div className="flex items-center gap-0.5 pr-1 opacity-100 transition-opacity sm:opacity-0 sm:group-hover:opacity-100 sm:group-focus-within:opacity-100">
        <button
          onClick={(e) => { e.stopPropagation(); onTogglePin(session.key, !pinned) }}
          className="shrink-0 rounded p-1 text-text-muted transition-colors hover:bg-amber-500/10 hover:text-amber-600"
          title={pinned ? unpinLabel : pinLabel}
          aria-label={pinned ? unpinLabel : pinLabel}
        >
          {pinned ? <UnpinIcon /> : <PinnedIcon />}
        </button>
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

function PinnedIcon() {
  return (
    <svg className="h-3.5 w-3.5" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth={2} strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
      <path d="M14 2l8 8-4 1-3 6-2-2-6 3 3-6-2-2 6-3 1-4Z" />
    </svg>
  )
}

function UnpinIcon() {
  return (
    <svg className="h-3.5 w-3.5" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth={2} strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
      <path d="M9 3l12 12-4 1-2 5-2-2-5 2 2-5-2-2 5-2 1-4Z" />
      <path d="M4 20l16-16" />
    </svg>
  )
}
