import { useState } from 'react'
import { Loader2, Plus, Search } from 'lucide-react'
import { Badge } from '@/components/ui/badge'
import { Command, CommandEmpty, CommandGroup, CommandItem, CommandList } from '@/components/ui/command'
import { Popover, PopoverAnchor, PopoverContent } from '@/components/ui/popover'
import { Command as CommandPrimitive } from 'cmdk'
import { assetClassLabel } from '@/lib/format'
import { useSymbolSearch } from '@/lib/queries'
import { useDebounced } from '@/lib/use-debounced'
import { cn } from '@/lib/utils'

/**
 * Search-as-you-type symbol input. Picks from Yahoo search results, or accepts
 * the typed text verbatim (for exact tickers and Coinbase "XXX.CB" symbols).
 */
export function SymbolPicker({
  onPick,
  placeholder = 'Search symbol or company…',
  busy = false,
  autoFocus = false,
  className,
}: {
  onPick: (symbol: string) => void
  placeholder?: string
  busy?: boolean
  autoFocus?: boolean
  className?: string
}) {
  const [query, setQuery] = useState('')
  const [open, setOpen] = useState(false)
  const debounced = useDebounced(query, 250)
  const search = useSymbolSearch(debounced)
  const typed = query.trim().toUpperCase()
  const results = search.data ?? []
  const typedIsResult = results.some((r) => r.symbol === typed)

  function pick(symbol: string) {
    onPick(symbol)
    setQuery('')
    setOpen(false)
  }

  return (
    <Popover open={open && query.trim().length > 0} onOpenChange={setOpen}>
      <Command shouldFilter={false} className={cn('overflow-visible bg-transparent', className)}>
        <PopoverAnchor asChild>
          <div className="relative">
            <Search className="pointer-events-none absolute top-1/2 left-2.5 size-4 -translate-y-1/2 text-muted-foreground" />
            {/* cmdk's input (not a plain <input>) so arrow keys / Enter select results. */}
            <CommandPrimitive.Input
              value={query}
              onValueChange={(v) => {
                setQuery(v)
                setOpen(true)
              }}
              onFocus={() => setOpen(true)}
              onKeyDown={(e) => {
                if (e.key === 'Escape') setOpen(false)
              }}
              placeholder={placeholder}
              autoFocus={autoFocus}
              disabled={busy}
              spellCheck={false}
              autoComplete="off"
              className="h-8 w-full min-w-0 rounded-lg border border-input bg-transparent py-1 pr-8 pl-8 text-base transition-colors outline-none placeholder:text-muted-foreground focus-visible:border-ring focus-visible:ring-3 focus-visible:ring-ring/50 disabled:pointer-events-none disabled:opacity-50 md:text-sm dark:bg-input/30"
            />
            {(busy || search.isFetching) && (
              <Loader2 className="absolute top-1/2 right-2.5 size-4 -translate-y-1/2 animate-spin text-muted-foreground" />
            )}
          </div>
        </PopoverAnchor>
        <PopoverContent
          className="w-(--radix-popover-trigger-width) min-w-80 p-0"
          align="start"
          onOpenAutoFocus={(e) => e.preventDefault()}
        >
          <CommandList>
            {search.isError && (
              <div className="px-3 py-2 text-sm text-muted-foreground">Search unavailable. Type an exact symbol.</div>
            )}
            {!search.isError && !search.isFetching && results.length === 0 && debounced.trim() && (
              <CommandEmpty>No matches.</CommandEmpty>
            )}
            {results.length > 0 && (
              <CommandGroup heading="Matches">
                {results.map((r) => (
                  <CommandItem key={r.symbol} value={r.symbol} onSelect={() => pick(r.symbol)} className="gap-3">
                    <span className="w-20 shrink-0 font-mono font-semibold">{r.symbol}</span>
                    <span className="min-w-0 flex-1 truncate text-muted-foreground">{r.name}</span>
                    {r.exchange && <span className="shrink-0 text-xs text-muted-foreground">{r.exchange}</span>}
                    {r.assetClass && (
                      <Badge variant="secondary" className="shrink-0">
                        {assetClassLabel[r.assetClass] ?? r.assetClass}
                      </Badge>
                    )}
                  </CommandItem>
                ))}
              </CommandGroup>
            )}
            {typed && !typedIsResult && (
              <CommandGroup>
                <CommandItem value={`__typed__${typed}`} onSelect={() => pick(typed)}>
                  <Plus className="size-4" /> Use “<span className="font-mono">{typed}</span>”
                </CommandItem>
              </CommandGroup>
            )}
          </CommandList>
        </PopoverContent>
      </Command>
    </Popover>
  )
}
