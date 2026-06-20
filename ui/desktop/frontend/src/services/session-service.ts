// Session service — wraps WS sessions.* calls
import { getWsClient } from '../lib/ws'

export interface SessionInfoResponse {
  key: string
  messageCount: number
  created: string
  updated: string
  label?: string
  channel?: string
  metadata?: Record<string, string>
}

export const sessionService = {
  list(agentId: string, limit = 30): Promise<{ sessions?: SessionInfoResponse[] }> {
    return getWsClient().call('sessions.list', { agentId, limit }) as Promise<{ sessions?: SessionInfoResponse[] }>
  },

  patch(key: string, payload: { label?: string; metadata?: Record<string, string> }): Promise<unknown> {
    return getWsClient().call('sessions.patch', { key, ...payload })
  },

  delete(key: string): Promise<unknown> {
    return getWsClient().call('sessions.delete', { key })
  },
}
