import { useMemo, useState } from 'react'
import { useParams } from 'react-router'
import { useQuery } from '@tanstack/react-query'
import { toast } from 'sonner'
import { Eye, Plus } from 'lucide-react'
import { Button } from '@/components/ui/button'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { Skeleton } from '@/components/ui/skeleton'
import { PriceChart } from '@/components/charts'
import { LotDialog } from '@/components/lot-dialog'
import { ChangeAmount, ChangePercent, FlashPrice, MarketDot, signClass } from '@/components/market'
import { PageHeader } from '@/components/page-header'
import { errorMessage } from '@/lib/errors'
import { assetClassLabel, formatCompact, formatMoney, formatNumber, formatPrice, formatSignedMoney } from '@/lib/format'
import { useQuote, useTotalValuation } from '@/lib/live'
import { useAddWatchlistSymbol, usePortfolios, useSymbolChart, useWatchlists, type ChartRange } from '@/lib/queries'
import { cn } from '@/lib/utils'
import { SymbolService } from '@bindings/services'

export function SymbolPage() {
  const symbol = decodeURIComponent(useParams().symbol ?? '').toUpperCase()
  const [range, setRange] = useState<ChartRange>('1D')
  const info = useQuery({ queryKey: ['symbol-info', symbol], queryFn: () => SymbolService.Resolve(symbol), retry: false })
  const quote = useQuote(symbol)
  const chart = useSymbolChart(symbol, range)
  const total = useTotalValuation()
  const watchlists = useWatchlists()
  const portfolios = usePortfolios()
  const addToWatchlist = useAddWatchlistSymbol()
  const [lotFor, setLotFor] = useState<number | null>(null)

  const position = total?.positions.find((p) => p.symbol === symbol)
  const inWatchlists = useMemo(
    () => (watchlists.data ?? []).filter((w) => w.items.some((i) => i.symbol === symbol)),
    [watchlists.data, symbol],
  )

  if (info.isError) {
    return (
      <>
        <PageHeader title={symbol} />
        <div className="p-8 text-center text-muted-foreground">{errorMessage(info.error)}</div>
      </>
    )
  }

  const meta = info.data
  const currency = quote?.currency || meta?.currency || chart.data?.currency || ''
  const subtitle = meta ? [meta.name, meta.exchange, assetClassLabel[meta.assetClass] ?? meta.assetClass].filter(Boolean).join(' · ') : undefined

  return (
    <>
      <PageHeader
        title={
          <span className="flex items-center gap-2">
            <span className="font-mono">{symbol}</span>
            {quote && <MarketDot state={quote.marketState} />}
          </span>
        }
        subtitle={subtitle}
        actions={
          <>
            <DropdownMenu>
              <DropdownMenuTrigger asChild>
                <Button variant="outline" disabled={!meta}>
                  <Eye /> {inWatchlists.length ? `In ${inWatchlists.length} watchlist${inWatchlists.length > 1 ? 's' : ''}` : 'Watch'}
                </Button>
              </DropdownMenuTrigger>
              <DropdownMenuContent align="end">
                <DropdownMenuLabel>Add to watchlist</DropdownMenuLabel>
                {(watchlists.data ?? []).map((w) => {
                  const has = inWatchlists.some((x) => x.id === w.id)
                  return (
                    <DropdownMenuItem
                      key={w.id}
                      disabled={has}
                      onSelect={() =>
                        addToWatchlist.mutate({ id: w.id, symbol }, { onSuccess: () => toast.success(`Added ${symbol} to ${w.name}`) })
                      }
                    >
                      {w.name}
                      {has && <span className="ml-auto text-xs text-muted-foreground">added</span>}
                    </DropdownMenuItem>
                  )
                })}
                {watchlists.data?.length === 0 && <DropdownMenuItem disabled>No watchlists yet</DropdownMenuItem>}
              </DropdownMenuContent>
            </DropdownMenu>
            <DropdownMenu>
              <DropdownMenuTrigger asChild>
                <Button disabled={!meta || !portfolios.data?.length}>
                  <Plus /> Add lot
                </Button>
              </DropdownMenuTrigger>
              <DropdownMenuContent align="end">
                <DropdownMenuLabel>Add to portfolio</DropdownMenuLabel>
                {(portfolios.data ?? []).map((p) => (
                  <DropdownMenuItem key={p.id} onSelect={() => setLotFor(p.id)}>
                    {p.name}
                  </DropdownMenuItem>
                ))}
              </DropdownMenuContent>
            </DropdownMenu>
          </>
        }
      />

      <div className="grid gap-4 p-4">
        <div className="flex flex-wrap items-end gap-x-6 gap-y-2">
          {quote ? (
            <>
              <div className="text-4xl font-semibold tracking-tight">
                <FlashPrice symbol={symbol} value={quote.price} className="[font-variant-numeric:normal]" />
                <span className="ml-2 font-mono text-base font-normal text-muted-foreground">{quote.currency}</span>
              </div>
              <div className="flex items-center gap-2 pb-1 text-lg">
                <ChangeAmount value={quote.change} digits={Math.abs(quote.price) < 1 ? 6 : 2} />
                <ChangePercent value={quote.changePercent} />
              </div>
            </>
          ) : meta && inWatchlists.length === 0 && !position ? (
            <p className="text-sm text-muted-foreground">Add {symbol} to a watchlist to follow its live price.</p>
          ) : (
            <Skeleton className="h-10 w-48" />
          )}
        </div>

        <PriceChart
          points={chart.data?.points ?? []}
          currency={currency}
          prevClose={chart.data?.prevClose ?? 0}
          range={range}
          onRange={setRange}
          loading={chart.isPending}
          fetching={chart.isFetching}
          error={chart.isError ? errorMessage(chart.error) : undefined}
        />

        <div className="grid gap-4 lg:grid-cols-2">
          {quote && (
            <section className="rounded-xl border bg-card p-4">
              <h2 className="mb-3 text-sm font-medium">Key stats</h2>
              <dl className="grid grid-cols-2 gap-x-6 gap-y-2 text-sm">
                <Stat label="Open" value={quote.open ? formatPrice(quote.open) : '—'} />
                <Stat label="Previous close" value={quote.prevClose ? formatPrice(quote.prevClose) : '—'} />
                <Stat label="Day range" value={quote.dayLow ? `${formatPrice(quote.dayLow)} – ${formatPrice(quote.dayHigh)}` : '—'} />
                <Stat label="52-week range" value={quote.low52 ? `${formatPrice(quote.low52)} – ${formatPrice(quote.high52)}` : '—'} />
                <Stat label="Volume" value={formatCompact(quote.volume) || '—'} />
                <Stat label="Market cap" value={formatCompact(quote.marketCap) || '—'} />
              </dl>
            </section>
          )}
          {position && (
            <section className="rounded-xl border bg-card p-4">
              <h2 className="mb-3 text-sm font-medium">Your position (all portfolios)</h2>
              <dl className="grid grid-cols-2 gap-x-6 gap-y-2 text-sm">
                <Stat label="Quantity" value={formatNumber(position.quantity)} />
                <Stat label="Market value" value={formatMoney(position.value, position.currency)} />
                <Stat label="Average cost" value={formatMoney(position.unitCost, position.currency)} />
                <Stat label="Cost basis" value={formatMoney(position.cost, position.currency)} />
                <Stat
                  label="Day change"
                  value={<span className={cn('tabular', signClass(position.dayChange))}>{formatSignedMoney(position.dayChange, position.currency)}</span>}
                />
                <Stat
                  label="Total gain"
                  value={
                    <span className="flex items-center justify-end gap-2">
                      <span className={cn('tabular', signClass(position.totalChange))}>{formatSignedMoney(position.totalChange, position.currency)}</span>
                      <ChangePercent value={position.totalChangePercent} className="text-xs" />
                    </span>
                  }
                />
                <Stat label="Weight of net worth" value={`${position.weight.toFixed(1)}%`} />
              </dl>
            </section>
          )}
        </div>
      </div>

      {lotFor !== null && (
        <LotDialog open onOpenChange={(o) => !o && setLotFor(null)} portfolioId={lotFor} symbol={symbol} />
      )}
    </>
  )
}

function Stat({ label, value }: { label: string; value: React.ReactNode }) {
  return (
    <div className="flex items-baseline justify-between gap-3 border-b border-border/50 pb-1.5">
      <dt className="text-muted-foreground">{label}</dt>
      <dd className="text-right font-medium tabular">{value}</dd>
    </div>
  )
}
