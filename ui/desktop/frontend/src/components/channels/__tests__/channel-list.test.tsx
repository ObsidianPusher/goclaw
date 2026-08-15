import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { describe, expect, it, vi, beforeEach } from 'vitest'
import { I18nextProvider } from 'react-i18next'

import i18n from '../../../i18n'
import { ChannelList } from '../ChannelList'

const fetchInstances = vi.fn()
const createInstance = vi.fn()
const updateInstance = vi.fn()
const deleteInstance = vi.fn()
const refreshStatus = vi.fn()

vi.mock('../../../hooks/use-channel-crud', () => ({
  useChannelCrud: () => ({
    instances: [
      {
        id: 'inst-1',
        name: 'telegram-sales',
        display_name: 'Sales Bot',
        channel_type: 'telegram',
        agent_id: 'agent-1',
        credentials: {},
        config: {},
        enabled: true,
        is_default: true,
        created_by: 'u1',
        created_at: '2026-08-12T00:00:00Z',
        updated_at: '2026-08-12T00:00:00Z',
      },
    ],
    loading: false,
    atLimit: false,
    telegramExists: true,
    discordExists: false,
    fetchInstances,
    createInstance,
    updateInstance,
    deleteInstance,
  }),
}))

vi.mock('../../../hooks/use-channel-status', () => ({
  useChannelStatus: () => ({
    statusMap: {},
    refreshStatus,
  }),
}))

vi.mock('../../../hooks/use-agent-crud', () => ({
  useAgentCrud: () => ({
    agents: [
      { id: 'agent-1', display_name: 'Support Agent', agent_key: 'support-agent' },
    ],
  }),
}))

vi.mock('../PairedDevicesSection', () => ({
  PairedDevicesSection: () => null,
}))

function renderList() {
  return render(
    <I18nextProvider i18n={i18n}>
      <ChannelList />
    </I18nextProvider>,
  )
}

describe('ChannelList', () => {
  beforeEach(() => {
    vi.clearAllMocks()
  })

  it('allows deleting a channel directly from the list', async () => {
    deleteInstance.mockResolvedValue(undefined)

    renderList()

    fireEvent.click(screen.getByRole('button', { name: /delete/i }))
    fireEvent.click(screen.getAllByRole('button', { name: /delete/i })[1]!)

    await waitFor(() => {
      expect(deleteInstance).toHaveBeenCalledWith('inst-1')
    })
  })
})
