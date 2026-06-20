import { create } from 'zustand'
import type { ChatMessage } from './chat-message-store'

interface Session {
  key: string
  agentId: string
  title: string
  lastMessageAt: number
  messageCount: number
  label?: string
  created: string | number | Date
  updated: string | number | Date
  metadata?: Record<string, string>
}

interface SessionState {
  sessions: Session[]
  activeSessionKey: string | null
  sessionMessages: Record<string, ChatMessage[]>

  setSessions: (sessions: Session[]) => void
  setActiveSession: (key: string | null) => void
  addSession: (session: Session) => void
  updateSession: (key: string, updates: Partial<Session>) => void
  removeSession: (key: string) => void
  setSessionMessages: (key: string, messages: ChatMessage[]) => void
  clearSessionMessages: (key: string) => void
}

export const useSessionStore = create<SessionState>((set) => ({
  sessions: [],
  activeSessionKey: null,
  sessionMessages: {},

  setSessions: (sessions) => set({ sessions }),
  setActiveSession: (key) => set({ activeSessionKey: key }),
  addSession: (session) => set((s) => ({ sessions: [session, ...s.sessions] })),
  updateSession: (key, updates) =>
    set((s) => ({
      sessions: s.sessions.map((sess) =>
        sess.key === key ? { ...sess, ...updates } : sess,
      ),
    })),
  removeSession: (key) =>
    set((s) => ({
      sessions: s.sessions.filter((sess) => sess.key !== key),
      activeSessionKey: s.activeSessionKey === key ? null : s.activeSessionKey,
      sessionMessages: Object.fromEntries(Object.entries(s.sessionMessages).filter(([sessionKey]) => sessionKey !== key)),
    })),
  setSessionMessages: (key, messages) =>
    set((s) => ({
      sessionMessages: {
        ...s.sessionMessages,
        [key]: messages,
      },
    })),
  clearSessionMessages: (key) =>
    set((s) => {
      if (!(key in s.sessionMessages)) return s
      const next = { ...s.sessionMessages }
      delete next[key]
      return { sessionMessages: next }
    }),
}))

export type { Session }
