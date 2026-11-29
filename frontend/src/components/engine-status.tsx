import { useEffect, useState } from 'react'
import { RefreshCw, TriangleAlert } from 'lucide-react'
import { SidebarMenuButton, SidebarMenuItem } from '@/components/ui/sidebar'
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip'
import { timeAgo } from '@/lib/format'
import { useEngineStatus } from '@/lib/live'
import { cn } from '@/lib/utils'
import { QuoteService } from '@bindings/engine'

/** Sidebar footer item: live/stale/error indicator with a refresh action. */
export function EngineStatusItem() {
  const status = useEngineStatus()
  const [now, setNow] = useState(() => Date.now())
  useEffect(() => {
    const t = setInterval(() => setNow(Date.now()), 5000)
    return () => clearInterval(t)
  }, [])

  if (!status) return null
  const recentError = status.lastErrorAt > 0 && now - status.lastErrorAt < 2 * 60_000 && status.lastErrorAt >= status.lastUpdateAt
  const label = !status.symbols
    ? 'No symbols tracked'
    : status.lastUpdateAt
      ? `Updated ${timeAgo(status.lastUpdateAt, now)}`
      : 'Waiting for quotes…'

  return (
    <SidebarMenuItem>
      <Tooltip>
        <TooltipTrigger asChild>
          <SidebarMenuButton onClick={() => QuoteService.Refresh()} className="text-xs text-muted-foreground">
            {recentError ? (
              <TriangleAlert className="text-amber-500" />
            ) : (
              <span className="flex size-4 items-center justify-center">
                <span className={cn('size-2 rounded-full', status.lastUpdateAt ? 'bg-gain' : 'bg-muted-foreground/40', status.lastUpdateAt && 'animate-pulse')} />
              </span>
            )}
            <span className="truncate">{recentError ? 'Quote errors' : label}</span>
            <RefreshCw className="ml-auto opacity-0 transition-opacity group-hover/menu-item:opacity-100" />
          </SidebarMenuButton>
        </TooltipTrigger>
        <TooltipContent side="right" className="max-w-80">
          {recentError ? <span className="break-words">{status.lastError}</span> : `${status.symbols} symbols · click to refresh now`}
        </TooltipContent>
      </Tooltip>
    </SidebarMenuItem>
  )
}
