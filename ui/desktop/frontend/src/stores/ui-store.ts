import { create } from 'zustand'
import { persist } from 'zustand/middleware'
import { getInitialLanguage } from '../lib/constants'

export type AppView = 'chat' | 'settings'
export type SettingsTab = 'appearance' | 'providers' | 'agents' | 'channels' | 'mcp' | 'skills' | 'tools' | 'traces' | 'storage' | 'about'

interface UiState {
  theme: 'dark' | 'light'
  locale: string
  timezone: string
  sidebarOpen: boolean
  sidebarWidth: number
  onboarded: boolean
  activeView: AppView
  settingsTab: SettingsTab
  toggleTheme: () => void
  setLocale: (locale: string) => void
  setTimezone: (tz: string) => void
  toggleSidebar: () => void
  setSidebarOpen: (open: boolean) => void
  openSidebar: () => void
  closeSidebar: () => void
  setSidebarWidth: (width: number) => void
  completeOnboarding: () => void
  resetOnboarding: () => void
  setActiveView: (view: AppView) => void
  setSettingsTab: (tab: SettingsTab) => void
  openSettings: (tab?: SettingsTab) => void
  closeSettings: () => void
}

export const useUiStore = create<UiState>()(
  persist(
    (set) => ({
      theme: 'light',
      locale: getInitialLanguage(),
      timezone: Intl.DateTimeFormat().resolvedOptions().timeZone,
      sidebarOpen: true,
      sidebarWidth: 260,
      onboarded: false,
      activeView: 'chat',
      settingsTab: 'appearance',
      toggleTheme: () =>
        set((s) => ({ theme: s.theme === 'dark' ? 'light' : 'dark' })),
      setLocale: (locale) =>
        set({ locale }),
      setTimezone: (tz) =>
        set({ timezone: tz }),
      toggleSidebar: () =>
        set((s) => ({ sidebarOpen: !s.sidebarOpen })),
      setSidebarOpen: (open) =>
        set({ sidebarOpen: open }),
      openSidebar: () =>
        set({ sidebarOpen: true }),
      closeSidebar: () =>
        set({ sidebarOpen: false }),
      setSidebarWidth: (width) =>
        set({ sidebarWidth: width }),
      completeOnboarding: () =>
        set({ onboarded: true }),
      resetOnboarding: () =>
        set({ onboarded: false }),
      setActiveView: (view) =>
        set({ activeView: view }),
      setSettingsTab: (tab) =>
        set({ settingsTab: tab }),
      openSettings: (tab) =>
        set({ activeView: 'settings', settingsTab: tab ?? 'appearance' }),
      closeSettings: () =>
        set({ activeView: 'chat' }),
    }),
    {
      name: 'goclaw-ui',
      partialize: (s) => ({
        theme: s.theme,
        locale: s.locale,
        timezone: s.timezone,
        sidebarOpen: s.sidebarOpen,
        sidebarWidth: s.sidebarWidth,
        onboarded: s.onboarded,
        activeView: s.activeView,
        settingsTab: s.settingsTab,
      }),
    }
  )
)
