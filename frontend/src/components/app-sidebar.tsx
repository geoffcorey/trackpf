import { NavLink, useMatch, useNavigate } from 'react-router'
import { Activity, Briefcase, Eye, LayoutDashboard, Plus, Search, Settings } from 'lucide-react'
import {
  Sidebar,
  SidebarContent,
  SidebarFooter,
  SidebarGroup,
  SidebarGroupAction,
  SidebarGroupContent,
  SidebarGroupLabel,
  SidebarHeader,
  SidebarMenu,
  SidebarMenuBadge,
  SidebarMenuButton,
  SidebarMenuItem,
  SidebarMenuSkeleton,
} from '@/components/ui/sidebar'
import { EngineStatusItem } from '@/components/engine-status'
import { NameDialog } from '@/components/name-dialog'
import { useCreatePortfolio, useCreateWatchlist, usePortfolios, useWatchlists } from '@/lib/queries'
import { useUi } from '@/lib/ui'

export function AppSidebar() {
  const navigate = useNavigate()
  const portfolios = usePortfolios()
  const watchlists = useWatchlists()
  const createPortfolio = useCreatePortfolio()
  const createWatchlist = useCreateWatchlist()
  const creating = useUi((s) => s.creating)
  const setCreating = useUi((s) => s.setCreating)
  const setPaletteOpen = useUi((s) => s.setPaletteOpen)

  return (
    <Sidebar collapsible="icon">
      <SidebarHeader>
        <SidebarMenu>
          <SidebarMenuItem>
            <SidebarMenuButton size="lg" asChild>
              <NavLink to="/">
                <div className="flex aspect-square size-8 items-center justify-center rounded-lg bg-emerald-600 text-white">
                  <Activity className="size-4" />
                </div>
                <span className="text-base font-semibold tracking-tight">trackpf</span>
              </NavLink>
            </SidebarMenuButton>
          </SidebarMenuItem>
        </SidebarMenu>
      </SidebarHeader>

      <SidebarContent>
        <SidebarGroup>
          <SidebarMenu>
            <SidebarMenuItem>
              <SidebarMenuButton onClick={() => setPaletteOpen(true)} tooltip="Search (Ctrl+K)" className="text-muted-foreground">
                <Search />
                <span>Search</span>
                <kbd className="ml-auto rounded border px-1.5 font-mono text-[10px]">Ctrl K</kbd>
              </SidebarMenuButton>
            </SidebarMenuItem>
            <NavItem to="/" end icon={<LayoutDashboard />} label="Overview" />
          </SidebarMenu>
        </SidebarGroup>

        <SidebarGroup>
          <SidebarGroupLabel>Portfolios</SidebarGroupLabel>
          <SidebarGroupAction title="New portfolio" onClick={() => setCreating('portfolio')}>
            <Plus /> <span className="sr-only">New portfolio</span>
          </SidebarGroupAction>
          <SidebarGroupContent>
            <SidebarMenu>
              {portfolios.isPending && <SidebarMenuSkeleton />}
              {portfolios.data?.map((p) => (
                <NavItem
                  key={p.id}
                  to={`/portfolios/${p.id}`}
                  icon={<Briefcase />}
                  label={p.name}
                  badge={p.lotCount > 0 ? p.lotCount : undefined}
                />
              ))}
              {portfolios.data?.length === 0 && <EmptyHint onClick={() => setCreating('portfolio')} label="Add a portfolio" />}
            </SidebarMenu>
          </SidebarGroupContent>
        </SidebarGroup>

        <SidebarGroup>
          <SidebarGroupLabel>Watchlists</SidebarGroupLabel>
          <SidebarGroupAction title="New watchlist" onClick={() => setCreating('watchlist')}>
            <Plus /> <span className="sr-only">New watchlist</span>
          </SidebarGroupAction>
          <SidebarGroupContent>
            <SidebarMenu>
              {watchlists.isPending && <SidebarMenuSkeleton />}
              {watchlists.data?.map((w) => (
                <NavItem
                  key={w.id}
                  to={`/watchlists/${w.id}`}
                  icon={<Eye />}
                  label={w.name}
                  badge={w.items.length > 0 ? w.items.length : undefined}
                />
              ))}
              {watchlists.data?.length === 0 && <EmptyHint onClick={() => setCreating('watchlist')} label="Add a watchlist" />}
            </SidebarMenu>
          </SidebarGroupContent>
        </SidebarGroup>
      </SidebarContent>

      <SidebarFooter>
        <SidebarMenu>
          <EngineStatusItem />
          <NavItem to="/settings" icon={<Settings />} label="Settings" />
        </SidebarMenu>
      </SidebarFooter>

      <NameDialog
        open={creating === 'portfolio'}
        onOpenChange={(o) => !o && setCreating(null)}
        title="New portfolio"
        description="Group the lots you hold, e.g. “Brokerage” or “Retirement”."
        submitLabel="Create"
        onSubmit={async (name) => {
          const p = await createPortfolio.mutateAsync(name)
          navigate(`/portfolios/${p.id}`)
        }}
      />
      <NameDialog
        open={creating === 'watchlist'}
        onOpenChange={(o) => !o && setCreating(null)}
        title="New watchlist"
        description="Track symbols you don't own."
        submitLabel="Create"
        onSubmit={async (name) => {
          const w = await createWatchlist.mutateAsync(name)
          navigate(`/watchlists/${w.id}`)
        }}
      />
    </Sidebar>
  )
}

function NavItem({
  to,
  icon,
  label,
  badge,
  end,
}: {
  to: string
  icon: React.ReactNode
  label: string
  badge?: number
  end?: boolean
}) {
  const isActive = useMatch({ path: to, end: end ?? false }) !== null
  return (
    <SidebarMenuItem>
      {/* The link must be the menu button itself (asChild) so the badge's peer styles apply. */}
      <SidebarMenuButton isActive={isActive} tooltip={label} asChild>
        <NavLink to={to} end={end}>
          {icon}
          <span className="truncate">{label}</span>
        </NavLink>
      </SidebarMenuButton>
      {badge !== undefined && <SidebarMenuBadge className="tabular-nums">{badge}</SidebarMenuBadge>}
    </SidebarMenuItem>
  )
}

function EmptyHint({ onClick, label }: { onClick: () => void; label: string }) {
  return (
    <SidebarMenuItem>
      <SidebarMenuButton onClick={onClick} className="text-muted-foreground">
        <Plus /> <span>{label}</span>
      </SidebarMenuButton>
    </SidebarMenuItem>
  )
}
