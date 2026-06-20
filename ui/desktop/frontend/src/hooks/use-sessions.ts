import { useEffect, useCallback } from 'react'
import { sessionService } from '../services/session-service'
import { useSessionStore } from '../stores/session-store'
import { useAgentStore } from '../stores/agent-store'
import { useChatMessageStore } from '../stores/chat-message-store'
import { useChatActivityStore } from '../stores/chat-activity-store'
import { sortSessionsByPinnedAndUpdated } from '../../../../shared/src/session-listing'

export function useSessions() {
  const sessions = useSessionStore((s) => s.sessions)
  const activeSessionKey = useSessionStore((s) => s.activeSessionKey)
  const setActiveSession = useSessionStore((s) => s.setActiveSession)
  const setSessions = useSessionStore((s) => s.setSessions)
  const removeSession = useSessionStore((s) => s.removeSession)
  const updateSession = useSessionStore((s) => s.updateSession)
  const selectedAgentId = useAgentStore((s) => s.selectedAgentId)

  // When agent changes, clear active session + chat, then fetch new sessions
  useEffect(() => {
    if (!selectedAgentId) return
    setActiveSession(null)
    useChatMessageStore.getState().clear()
    useChatActivityStore.getState().clear()
    let cancelled = false
    sessionService.list(selectedAgentId)
      .then((result) => {
        if (cancelled) return
        const list = (result?.sessions || []).map((s) => ({
          key: s.key,
          agentId: selectedAgentId,
          title: s.label || 'Untitled',
          label: s.label,
          lastMessageAt: new Date(s.updated || s.created).getTime(),
          messageCount: s.messageCount || 0,
          created: s.created,
          updated: s.updated,
          metadata: s.metadata,
        }))
        setSessions(sortSessionsByPinnedAndUpdated(list))
      })
      .catch(console.error)
    return () => { cancelled = true }
  }, [selectedAgentId, setSessions, setActiveSession])

  // "New Chat" just clears active session + chat.
  // Actual session is created by sendMessage on first message (auto-session-creation).
  const createSession = useCallback(() => {
    setActiveSession(null)
    useChatMessageStore.getState().clear()
    useChatActivityStore.getState().clear()
  }, [setActiveSession])

  const deleteSession = useCallback(async (key: string) => {
    try {
      await sessionService.delete(key)
    } catch { /* best effort */ }
    removeSession(key)
    if (activeSessionKey === key) {
      setActiveSession(null)
      useChatMessageStore.getState().clear()
      useChatActivityStore.getState().clear()
    }
  }, [activeSessionKey, removeSession, setActiveSession])

  const renameSession = useCallback(async (key: string, label: string) => {
    const nextLabel = label.trim()
    if (!nextLabel) return
    await sessionService.patch(key, { label: nextLabel })
    updateSession(key, { title: nextLabel })
  }, [updateSession])

  const togglePinned = useCallback(async (key: string, pinned: boolean) => {
    await sessionService.patch(key, {
      metadata: pinned ? { pinned: '1' } : { pinned: '' },
    })
    updateSession(key, { metadata: pinned ? { pinned: '1' } : undefined })
  }, [updateSession])

  return { sessions, activeSessionKey, setActiveSession, createSession, deleteSession, renameSession, togglePinned }
}
