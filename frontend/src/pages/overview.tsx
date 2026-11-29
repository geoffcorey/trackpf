import { useMemo, useState } from 'react'
import { Link } from 'react-router'
import { Briefcase, Eye } from 'lucide-react'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import { AllocationBars, ValueChart, type AllocationItem } from '@/components/charts'
import { ChangePercent, FlashPrice, StatCard, signClass } from '@/components/market'
import { PageHeader } from '@/components/page-header'
import { assetClassLabel, formatMoney, formatSignedMoney } from '@/lib/format'
import { usePortfolioValuation, useQuote, useTotalValuation } from '@/lib/live'
import { usePortfolioHistory, usePortfolios, useSettings, useWatchlists, type ChartRange } from '@/lib/queries'
import { cn } from '@/lib/utils'
import type { PortfolioSummary } from '@bindings/services'

export function OverviewPage() {
  const portfolios = usePortfolios()
  const watchlists = useWatchlists()
  const settings = useSettings()
  const total = useTotalValuation()
  const base = total?.currency ?? settings.data?.baseCurrency ?? 'USD'
  const hasLots = (portfolios.data ?? []).some((p) => p.lotCount > 0)
  const ready = !!total?.complete
  const [range, setRange] = useState<ChartRange>('1Y')
  const history = usePortfolioHistory(0, range)

  const byHolding = useMemo<AllocationItem[]>(
    () => (total?.positions ?? []).map((p) => ({ label: p.symbol, sublabel: p.name, value: p.value, weight: p.weight })),
    [total],
  )
  const byClass = useMemo<AllocationItem[]>(() => {
    const m = new Map<string, AllocationItem>()
    for (const p of total?.positions ?? []) {
      const label = assetClassLabel[p.assetClass] ?? (p.assetClass || 'Other')
      const cur = m.get(label) ?? { label, value: 0, weight: 0 }
      cur.value += p.value
      cur.weight += p.weight
      m.set(label, cur)
    }
    return [...m.values()]
  }, [total])

  return (
    <>
      <PageHeader title="Overview" subtitle={`All portfolios · ${base}`} />
      <div className="grid gap-6 p-4">
        {hasLots && (
          <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
            <StatCard
              label="Net worth"
              value={total?.value ?? 0}
              currency={base}
              loading={!ready}
              hint={total?.pending.length ? `Waiting for ${total.pending.join(', ')}` : 'Waiting for prices…'}
            />
            <StatCard label="Day change" value={total?.dayChange ?? 0} currency={base} deltaPercent={total?.dayChangePercent} colorValue loading={!ready} />
            <StatCard label="Total gain" value={total?.totalChange ?? 0} currency={base} deltaPercent={total?.totalChangePercent} colorValue loading={!ready} />
            <StatCard label="Cost basis" value={total?.cost ?? 0} currency={base} loading={!ready} />
          </div>
        )}

        {hasLots && (
          <>
            <ValueChart
              title="Net worth over time"
              points={history.data?.points ?? []}
              currency={history.data?.currency ?? base}
              missing={history.data?.missing ?? []}
              range={range}
              onRange={setRange}
              loading={history.isPending}
              fetching={history.isFetching}
            />
            {ready && (
              <div className="grid gap-4 lg:grid-cols-2">
                <AllocationBars title="Allocation by holding" items={byHolding} currency={base} />
                <AllocationBars title="Allocation by asset type" items={byClass} currency={base} />
              </div>
            )}
          </>
        )}

        <section className="grid gap-3">
          <h2 className="text-sm font-medium text-muted-foreground">Portfolios</h2>
          <div className="grid grid-cols-[repeat(auto-fill,minmax(17rem,1fr))] gap-3">
            {portfolios.data?.map((p) => <PortfolioCard key={p.id} portfolio={p} />)}
            {portfolios.data?.length === 0 && (
              <p className="text-sm text-muted-foreground">No portfolios yet. Use + next to “Portfolios” in the sidebar.</p>
            )}
          </div>
        </section>

        <section className="grid gap-3">
          <h2 className="text-sm font-medium text-muted-foreground">Watchlists</h2>
          <div className="grid grid-cols-[repeat(auto-fill,minmax(17rem,1fr))] gap-3">
            {watchlists.data?.map((w) => (
              <Link key={w.id} to={`/watchlists/${w.id}`}>
                <Card className="h-full gap-3 transition-colors hover:bg-muted/40">
                  <CardHeader>
                    <CardTitle className="flex items-center gap-2">
                      <Eye className="size-4 text-sky-500" /> {w.name}
                    </CardTitle>
                  </CardHeader>
                  <CardContent className="grid gap-1.5">
                    {w.items.slice(0, 6).map((i) => (
                      <MiniQuote key={i.symbol} symbol={i.symbol} />
                    ))}
                    {w.items.length > 6 && <div className="text-xs text-muted-foreground">+{w.items.length - 6} more</div>}
                    {w.items.length === 0 && <div className="text-sm text-muted-foreground">Empty</div>}
                  </CardContent>
                </Card>
              </Link>
            ))}
            {watchlists.data?.length === 0 && (
              <p className="text-sm text-muted-foreground">No watchlists yet. Use + next to “Watchlists” in the sidebar.</p>
            )}
          </div>
        </section>
      </div>
    </>
  )
}

function PortfolioCard({ portfolio: p }: { portfolio: PortfolioSummary }) {
  const v = usePortfolioValuation(p.id)
  return (
    <Link to={`/portfolios/${p.id}`}>
      <Card className="h-full gap-2 transition-colors hover:bg-muted/40">
        <CardHeader>
          <CardTitle className="flex items-center gap-2">
            <Briefcase className="size-4 text-emerald-500" /> {p.name}
          </CardTitle>
        </CardHeader>
        <CardContent>
          {p.lotCount === 0 ? (
            <div className="text-sm text-muted-foreground">No lots yet</div>
          ) : v?.complete ? (
            <>
              <div className="text-xl font-semibold tracking-tight tabular">{formatMoney(v.value, v.currency)}</div>
              <div className="flex items-center gap-2 text-sm">
                <span className={cn('tabular', signClass(v.dayChange))}>{formatSignedMoney(v.dayChange, v.currency)}</span>
                <ChangePercent value={v.dayChangePercent} />
                <span className="text-muted-foreground">today</span>
              </div>
            </>
          ) : (
            <Skeleton className="h-12 w-40" />
          )}
        </CardContent>
      </Card>
    </Link>
  )
}

function MiniQuote({ symbol }: { symbol: string }) {
  const q = useQuote(symbol)
  return (
    <div className="flex items-center justify-between gap-3 text-sm">
      <span className="font-mono font-medium">{symbol}</span>
      {q ? (
        <span className="flex items-center gap-3">
          <FlashPrice symbol={symbol} value={q.price} className="text-muted-foreground" />
          <ChangePercent value={q.changePercent} className="w-16 text-right" />
        </span>
      ) : (
        <Skeleton className="h-4 w-24" />
      )}
    </div>
  )
}
