import { HashRouter, Route, Routes } from 'react-router'
import { SidebarInset, SidebarProvider } from '@/components/ui/sidebar'
import { Toaster } from '@/components/ui/sonner'
import { TooltipProvider } from '@/components/ui/tooltip'
import { AppSidebar } from '@/components/app-sidebar'
import { useDataChangedEvents, useSettings } from '@/lib/queries'
import { useLiveSync } from '@/lib/live'
import { useApplyTheme, type ThemeSetting } from '@/lib/theme'
import { OverviewPage } from '@/pages/overview'
import { PortfolioPage } from '@/pages/portfolio'
import { SettingsPage } from '@/pages/settings'
import { WatchlistPage } from '@/pages/watchlist'
import { NotFound } from '@/pages/not-found'

export default function App() {
  const settings = useSettings()
  const theme = useApplyTheme(settings.data?.theme as ThemeSetting | undefined)
  useDataChangedEvents()
  useLiveSync()

  return (
    // Hash routing: the webview always loads index.html, so deep paths never hit the asset server.
    <HashRouter>
      <TooltipProvider delayDuration={300}>
        <SidebarProvider>
          <AppSidebar />
          <SidebarInset>
            <Routes>
              <Route path="/" element={<OverviewPage />} />
              <Route path="/portfolios/:id" element={<PortfolioPage />} />
              <Route path="/watchlists/:id" element={<WatchlistPage />} />
              <Route path="/settings" element={<SettingsPage />} />
              <Route path="*" element={<NotFound what="page" />} />
            </Routes>
          </SidebarInset>
        </SidebarProvider>
        <Toaster theme={theme} position="bottom-right" richColors />
      </TooltipProvider>
    </HashRouter>
  )
}
