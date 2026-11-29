import { useEffect, useState } from 'react'
import { useNavigate } from 'react-router'
import { Briefcase, Eye, FileUp, LayoutDashboard, Plus, RefreshCw, Settings } from 'lucide-react'
import {
  Command,
  CommandDialog,
  CommandEmpty,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
  CommandShortcut,
} from '@/components/ui/command'
import { Badge } from '@/components/ui/badge'
import { assetClassLabel } from '@/lib/format'
import { usePortfolios, useSymbolSearch, useWatchlists } from '@/lib/queries'
import { useDebounced } from '@/lib/use-debounced'
import { useUi } from '@/lib/ui'
import { QuoteService } from '@bindings/engine'

/** ⌘K / Ctrl+K: jump anywhere, find any symbol, run common actions. */
export function CommandPalette() {
  const navigate = useNavigate()
  const open = useUi((s) => s.paletteOpen)
  const setOpen = useUi((s) => s.setPaletteOpen)
  const setCreating = useUi((s) => s.setCreating)
  const setImportOpen = useUi((s) => s.setImportOpen)
  const [query, setQuery] = useState('')
  const debounced = useDebounced(query, 250)
  const search = useSymbolSearch(debounced)
  const portfolios = usePortfolios()
  const watchlists = useWatchlists()

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'k') {
        e.preventDefault()
        setOpen(!useUi.getState().paletteOpen)
      }
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [setOpen])

  const run = (fn: () => void) => {
    setOpen(false)
    setQuery('')
    fn()
  }
  const typed = query.trim().toUpperCase()
  const results = debounced.trim() ? (search.data ?? []) : []

  return (
    <CommandDialog open={open} onOpenChange={(o) => { setOpen(o); if (!o) setQuery('') }} title="Search trackpf" description="Jump to a page, find a symbol, or run an action">
      {/* This shadcn CommandDialog doesn't create the cmdk root; we must. */}
      <Command>
        <CommandInput placeholder="Search symbols, portfolios, watchlists…" value={query} onValueChange={setQuery} />
        <CommandList>
          <CommandEmpty>{search.isFetching ? 'Searching…' : 'No results.'}</CommandEmpty>

          {results.length > 0 && (
            <CommandGroup heading="Symbols">
              {results.map((r) => (
                <CommandItem
                  key={r.symbol}
                  value={`symbol:${r.symbol} ${r.name}`}
                  keywords={[query]}
                  onSelect={() => run(() => navigate(`/symbols/${encodeURIComponent(r.symbol)}`))}
                  className="gap-3"
                >
                  <span className="w-20 shrink-0 font-mono font-semibold">{r.symbol}</span>
                  <span className="min-w-0 flex-1 truncate text-muted-foreground">{r.name}</span>
                  {r.exchange && <span className="shrink-0 text-xs text-muted-foreground">{r.exchange}</span>}
                  {r.assetClass && <Badge variant="secondary">{assetClassLabel[r.assetClass] ?? r.assetClass}</Badge>}
                </CommandItem>
              ))}
            </CommandGroup>
          )}
          {typed && !results.some((r) => r.symbol === typed) && /^[A-Z0-9.^=-]{1,20}$/.test(typed) && (
            <CommandGroup heading="Symbol">
              <CommandItem value={`symbol-typed:${typed}`} keywords={[query]} onSelect={() => run(() => navigate(`/symbols/${encodeURIComponent(typed)}`))}>
                Open <span className="font-mono font-semibold">{typed}</span>
              </CommandItem>
            </CommandGroup>
          )}

          <CommandGroup heading="Go to">
            <CommandItem value="go overview dashboard" onSelect={() => run(() => navigate('/'))}>
              <LayoutDashboard /> Overview
            </CommandItem>
            {portfolios.data?.map((p) => (
              <CommandItem key={`p${p.id}`} value={`go portfolio ${p.name}`} onSelect={() => run(() => navigate(`/portfolios/${p.id}`))}>
                <Briefcase /> {p.name}
                <CommandShortcut>Portfolio</CommandShortcut>
              </CommandItem>
            ))}
            {watchlists.data?.map((w) => (
              <CommandItem key={`w${w.id}`} value={`go watchlist ${w.name}`} onSelect={() => run(() => navigate(`/watchlists/${w.id}`))}>
                <Eye /> {w.name}
                <CommandShortcut>Watchlist</CommandShortcut>
              </CommandItem>
            ))}
            <CommandItem value="go settings preferences" onSelect={() => run(() => navigate('/settings'))}>
              <Settings /> Settings
            </CommandItem>
          </CommandGroup>

          <CommandGroup heading="Actions">
            <CommandItem value="action new portfolio create" onSelect={() => run(() => setCreating('portfolio'))}>
              <Plus /> New portfolio
            </CommandItem>
            <CommandItem value="action new watchlist create" onSelect={() => run(() => setCreating('watchlist'))}>
              <Plus /> New watchlist
            </CommandItem>
            <CommandItem value="action import ticker yaml csv" onSelect={() => run(() => setImportOpen(true))}>
              <FileUp /> Import from ticker or CSV…
            </CommandItem>
            <CommandItem value="action refresh quotes" onSelect={() => run(() => QuoteService.Refresh())}>
              <RefreshCw /> Refresh quotes now
            </CommandItem>
          </CommandGroup>
        </CommandList>
      </Command>
    </CommandDialog>
  )
}
