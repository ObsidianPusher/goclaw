import { useUiStore } from '../../stores/ui-store'
import { Sidebar } from './Sidebar'
import { UpdateBanner } from './UpdateBanner'
import { SettingsView } from '../settings/SettingsView'

interface AppShellProps {
  children: React.ReactNode // ChatCanvas
}

export function AppShell({ children }: AppShellProps) {
  const sidebarOpen = useUiStore((s) => s.sidebarOpen)
  const closeSidebar = useUiStore((s) => s.closeSidebar)
  const activeView = useUiStore((s) => s.activeView)

  let mainContent: React.ReactNode
  switch (activeView) {
    case 'settings':
      mainContent = <SettingsView />
      break
    default:
      mainContent = children
  }

  return (
    <div className="relative h-dvh flex bg-surface-primary overflow-hidden">
      {/* Wails drag region — transparent overlay at the top edge */}
      <div className="wails-drag fixed top-0 left-0 right-0 h-8 z-40 pointer-events-auto" />

      {/* Mobile backdrop for sidebar/settings overlays */}
      {sidebarOpen && (
        <button
          type="button"
          aria-label="关闭侧边栏"
          onClick={closeSidebar}
          className="fixed inset-0 z-30 bg-black/40 backdrop-blur-[2px] md:hidden"
        />
      )}

      <div className="relative z-40 flex h-full w-full gap-0 md:gap-2 p-0 md:p-3">
        {/* Sidebar panel */}
        <aside
          className={[
            'floating-panel flex flex-col shrink-0 overflow-hidden transition-transform duration-200 ease-out',
            'fixed inset-y-0 left-0 z-40 w-[min(86vw,18rem)] rounded-none border-r md:static md:m-0 md:w-[260px] md:rounded-2xl md:border',
            sidebarOpen ? 'translate-x-0' : '-translate-x-full md:translate-x-0',
          ].join(' ')}
        >
          <Sidebar />
        </aside>

        {/* Main panel — chat or settings */}
        <main className="floating-panel flex min-w-0 flex-1 flex-col overflow-hidden md:rounded-2xl">
          <UpdateBanner />
          {mainContent}
        </main>
      </div>
    </div>
  )
}
