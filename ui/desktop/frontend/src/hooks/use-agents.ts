import { useEffect, useCallback, useState } from 'react'
import { agentService } from '../services/agent-service'
import { useAgentStore } from '../stores/agent-store'
import type { Agent } from '../stores/agent-store'
import { getWsClient } from '../lib/ws'

// Module-level flag: prevents re-fetching agents on every component mount.
// Multiple components call useAgents() — only the first triggers the fetch.
let didFetchAgents = false

export function useAgents() {
  const agents = useAgentStore((s) => s.agents)
  const selectedAgentId = useAgentStore((s) => s.selectedAgentId)
  const setAgents = useAgentStore((s) => s.setAgents)
  const selectAgent = useAgentStore((s) => s.selectAgent)
  const [connected, setConnected] = useState(() => {
    try {
      return getWsClient().isConnected
    } catch {
      return false
    }
  })

  useEffect(() => {
    let ws: ReturnType<typeof getWsClient> | null = null
    const handleConnectionChange = (nextConnected: boolean) => setConnected(nextConnected)
    try {
      ws = getWsClient()
    } catch {
      setConnected(false)
      return
    }

    setConnected(ws.isConnected)
    ws.onConnectionChange(handleConnectionChange)
    return () => {
      ws?.offConnectionChange(handleConnectionChange)
    }
  }, [])

  const fetchAgents = useCallback(async () => {
    try {
      const result = await agentService.listItems()

      const mapped: Agent[] = (result.agents ?? []).map((a) => ({
        id: a.id,
        key: a.agent_key,
        name: a.display_name || a.agent_key,
        model: a.model ?? 'unknown',
        status: 'online' as const,
        emoji: a.emoji ?? (typeof a.other_config?.emoji === 'string' ? a.other_config.emoji : undefined),
      }))

      setAgents(mapped)
      const current = useAgentStore.getState().selectedAgentId
      const currentIsValid = !!current && mapped.some((a) => a.id === current)
      if (!currentIsValid && mapped.length > 0) {
        const preferred = result.agents?.find((a) => a.is_default) ?? result.agents?.[0]
        const next = preferred ? mapped.find((a) => a.id === preferred.id) : mapped[0]
        if (next) selectAgent(next.id)
      }
      return mapped
    } catch (err) {
      console.error('Failed to fetch agents:', err)
      didFetchAgents = false
      return []
    }
  }, [setAgents, selectAgent])

  // Fetch once globally, auto-select first agent only if none selected
  useEffect(() => {
    if (!connected) return
    if (didFetchAgents) return
    didFetchAgents = true
    fetchAgents()
  }, [connected, fetchAgents])

  const selectedAgent = agents.find((a) => a.id === selectedAgentId) ?? null

  return {
    agents,
    selectedAgent,
    selectedAgentId,
    selectAgent,
    refreshAgents: () => {
      didFetchAgents = false // allow re-fetch
      return fetchAgents()
    },
  }
}
