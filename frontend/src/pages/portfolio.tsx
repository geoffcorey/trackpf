import { Fragment, useMemo, useState } from 'react'
import { useNavigate, useParams } from 'react-router'
import { ChevronRight, MoreHorizontal, Pencil, Plus, Trash2 } from 'lucide-react'
import { Button } from '@/components/ui/button'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { Skeleton } from '@/components/ui/skeleton'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip'
import { ValueChart } from '@/components/charts'
import { ConfirmDialog } from '@/components/confirm-dialog'
import { SymbolLink } from '@/components/symbol-link'
import { LotDialog } from '@/components/lot-dialog'
import { ChangePercent, FlashPrice, MarketDot, StatCard, signClass } from '@/components/market'
import { NameDialog } from '@/components/name-dialog'
import { PageHeader } from '@/components/page-header'
import { SortableHead } from '@/components/sortable-head'
import { formatDate, formatMoney, formatNumber, formatSignedMoney } from '@/lib/format'
import { usePortfolioValuation, type LiveValuation } from '@/lib/live'
import {
  useDeleteLot,
  useDeletePortfolio,
  usePortfolio,
  usePortfolioHistory,
  useRenamePortfolio,
  useSettings,
  type ChartRange,
} from '@/lib/queries'
import { sortRows, useTableSort } from '@/lib/sort'
import { cn } from '@/lib/utils'
import type { Lot } from '@bindings/services'
import type { Position } from '@bindings/engine'
import { NotFound } from './not-found'

type Holding = {
  symbol: string
  name: string
  currency: string // trading currency (lot costs)
  quantity: number
  lots: Lot[]
  position?: Position // live, in base currency
}

function holdingsFrom(lots: Lot[], valuation: LiveValuation | undefined): Holding[] {
  const bySymbol = new Map<string, Holding>()
  for (const lot of lots) {
    let h = bySymbol.get(lot.symbol)
    if (!h) {
      h = { symbol: lot.symbol, name: lot.name, currency: lot.currency, quantity: 0, lots: [] }
      bySymbol.set(lot.symbol, h)
    }
    h.quantity += Number(lot.quantity)
    h.lots.push(lot)
  }
  for (const p of valuation?.positions ?? []) {
    const h = bySymbol.get(p.symbol)
    if (h) h.position = p
  }
  return [...bySymbol.values()].sort(
    (a, b) => (b.position?.value ?? -1) - (a.position?.value ?? -1) || a.symbol.localeCompare(b.symbol),
  )
}

/** Today's price move per unit, in base currency (Position.price is per unit, base currency). */
const unitDayChange = (p: Position) => (p.quantity ? p.dayChange / p.quantity : 0)

const SORT_KEYS = ['symbol', 'quantity', 'price', 'change', 'value', 'day', 'total', 'weight'] as const
type SortKey = (typeof SORT_KEYS)[number]

function holdingSortValue(h: Holding, key: SortKey) {
  const p = h.position
  switch (key) {
    case 'symbol':
      return h.symbol
    case 'quantity':
      return h.quantity
    case 'price':
      return p?.price
    case 'change':
      return p && unitDayChange(p)
    case 'value':
      return p?.value
    case 'day':
      return p?.dayChange
    case 'total':
      return p?.totalChange
    case 'weight':
      return p?.weight
  }
}

type LotDialogState = { open: false } | { open: true; lot?: Lot; symbol?: string }

export function PortfolioPage() {
  const id = Number(useParams().id)
  const navigate = useNavigate()
  const portfolio = usePortfolio(id)
  const valuation = usePortfolioValuation(id)
  const settings = useSettings()
  const rename = useRenamePortfolio()
  const del = useDeletePortfolio()
  const delLot = useDeleteLot()
  const [dialog, setDialog] = useState<'rename' | 'delete' | null>(null)
  const [lotDialog, setLotDialog] = useState<LotDialogState>({ open: false })
  const [deletingLot, setDeletingLot] = useState<Lot | null>(null)
  const [expanded, setExpanded] = useState<Set<string>>(new Set())
  const [range, setRange] = useState<ChartRange>('1Y')
  const history = usePortfolioHistory(id, range)
  const { sort, toggle: toggleSort } = useTableSort('portfolio', SORT_KEYS)
  const holdings = useMemo(
    () => sortRows(holdingsFrom(portfolio.data?.lots ?? [], valuation), sort, (h, k) => holdingSortValue(h, k as SortKey)),
    [portfolio.data, valuation, sort],
  )

  if (portfolio.isPending)
    return (
      <>
        <PageHeader title={<Skeleton className="h-5 w-40" />} />
        <div className="space-y-2 p-4">
          <Skeleton className="h-24" />
          <Skeleton className="h-10" />
        </div>
      </>
    )
  if (!portfolio.data) return <NotFound what="portfolio" />
  const p = portfolio.data
  const base = valuation?.currency ?? settings.data?.baseCurrency ?? 'USD'
  const ready = !!valuation?.complete && holdings.length > 0
  const waitingHint = valuation?.pending.length ? `Waiting for ${valuation.pending.join(', ')}` : 'Waiting for prices…'

  const toggle = (symbol: string) =>
    setExpanded((prev) => {
      const next = new Set(prev)
      if (next.has(symbol)) next.delete(symbol)
      else next.add(symbol)
      return next
    })

  return (
    <>
      <PageHeader
        title={p.name}
        subtitle={`${holdings.length} holding${holdings.length === 1 ? '' : 's'} · ${p.lots.length} lot${p.lots.length === 1 ? '' : 's'} · ${base}`}
        actions={
          <>
            <Button onClick={() => setLotDialog({ open: true })}>
              <Plus /> Add lot
            </Button>
            <DropdownMenu>
              <DropdownMenuTrigger asChild>
                <Button variant="ghost" size="icon" aria-label="Portfolio actions">
                  <MoreHorizontal />
                </Button>
              </DropdownMenuTrigger>
              <DropdownMenuContent align="end">
                <DropdownMenuItem onSelect={() => setDialog('rename')}>
                  <Pencil /> Rename
                </DropdownMenuItem>
                <DropdownMenuSeparator />
                <DropdownMenuItem variant="destructive" onSelect={() => setDialog('delete')}>
                  <Trash2 /> Delete portfolio
                </DropdownMenuItem>
              </DropdownMenuContent>
            </DropdownMenu>
          </>
        }
      />

      <div className="grid gap-4 p-4">
        {holdings.length === 0 ? (
          <div className="flex flex-col items-center justify-center gap-3 rounded-xl border border-dashed py-20 text-center">
            <p className="font-medium">No lots yet</p>
            <p className="max-w-md text-sm text-muted-foreground">
              Add each purchase you hold: symbol, quantity, and what you paid per share.
            </p>
            <Button onClick={() => setLotDialog({ open: true })}>
              <Plus /> Add your first lot
            </Button>
          </div>
        ) : (
          <>
            <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
              <StatCard label="Market value" value={valuation?.value ?? 0} currency={base} loading={!ready} hint={waitingHint} />
              <StatCard
                label="Day change"
                value={valuation?.dayChange ?? 0}
                currency={base}
                deltaPercent={valuation?.dayChangePercent}
                colorValue
                loading={!ready}
              />
              <StatCard
                label="Total gain"
                value={valuation?.totalChange ?? 0}
                currency={base}
                deltaPercent={valuation?.totalChangePercent}
                colorValue
                loading={!ready}
              />
              <StatCard label="Cost basis" value={valuation?.cost ?? 0} currency={base} loading={!ready} />
            </div>

            <ValueChart
              points={history.data?.points ?? []}
              currency={history.data?.currency ?? base}
              missing={history.data?.missing ?? []}
              range={range}
              onRange={setRange}
              loading={history.isPending}
              fetching={history.isFetching}
            />

            <div className="rounded-xl border">
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead className="w-8" />
                    <SortableHead sortKey="symbol" sort={sort} onSort={toggleSort} firstDir="asc">
                      Symbol
                    </SortableHead>
                    <SortableHead sortKey="quantity" sort={sort} onSort={toggleSort} align="right">
                      Quantity
                    </SortableHead>
                    <SortableHead sortKey="price" sort={sort} onSort={toggleSort} align="right">
                      Price
                    </SortableHead>
                    <SortableHead sortKey="change" sort={sort} onSort={toggleSort} align="right">
                      Change
                    </SortableHead>
                    <SortableHead sortKey="value" sort={sort} onSort={toggleSort} align="right">
                      Value
                    </SortableHead>
                    <SortableHead sortKey="day" sort={sort} onSort={toggleSort} align="right">
                      Day
                    </SortableHead>
                    <SortableHead sortKey="total" sort={sort} onSort={toggleSort} align="right">
                      Total gain
                    </SortableHead>
                    <SortableHead sortKey="weight" sort={sort} onSort={toggleSort} className="w-32">
                      Weight
                    </SortableHead>
                    <TableHead className="w-10" />
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {holdings.map((h) => {
                    const pos = h.position
                    const open = expanded.has(h.symbol)
                    return (
                      <Fragment key={h.symbol}>
                        <TableRow className="cursor-pointer" onClick={() => toggle(h.symbol)} data-state={open ? 'selected' : undefined}>
                          <TableCell className="pr-0">
                            <ChevronRight
                              className={cn('size-4 text-muted-foreground transition-transform', open && 'rotate-90')}
                              aria-label={open ? 'Collapse lots' : 'Expand lots'}
                            />
                          </TableCell>
                          <TableCell className="max-w-64">
                            <div className="flex items-center gap-2">
                              <SymbolLink symbol={h.symbol} />
                              {pos && <MarketDot state={pos.marketState} />}
                            </div>
                            <div className="truncate text-xs text-muted-foreground">
                              {h.name}
                              {h.lots.length > 1 && ` · ${h.lots.length} lots`}
                            </div>
                          </TableCell>
                          <TableCell className="text-right tabular">{formatNumber(h.quantity)}</TableCell>
                          {pos ? (
                            <>
                              <TableCell className="text-right">
                                <FlashPrice symbol={h.symbol} value={pos.price} currency={pos.currency} />
                              </TableCell>
                              <TableCell className={cn('text-right tabular', signClass(unitDayChange(pos)))}>
                                {formatSignedMoney(unitDayChange(pos), pos.currency)}
                              </TableCell>
                              <TableCell className="text-right font-medium tabular">{formatMoney(pos.value, pos.currency)}</TableCell>
                              <TableCell className="text-right">
                                <div className={cn('tabular', signClass(pos.dayChange))}>{formatSignedMoney(pos.dayChange, pos.currency)}</div>
                                <ChangePercent value={pos.dayChangePercent} className="text-xs" />
                              </TableCell>
                              <TableCell className="text-right">
                                <div className={cn('tabular', signClass(pos.totalChange))}>{formatSignedMoney(pos.totalChange, pos.currency)}</div>
                                <ChangePercent value={pos.totalChangePercent} className="text-xs" />
                              </TableCell>
                              <TableCell>
                                <div className="flex items-center gap-2">
                                  <div className="h-1.5 flex-1 rounded-full bg-muted">
                                    <div className="h-full rounded-full bg-primary/70" style={{ width: `${Math.min(100, pos.weight)}%` }} />
                                  </div>
                                  <span className="w-11 text-right text-xs text-muted-foreground tabular">{pos.weight.toFixed(1)}%</span>
                                </div>
                              </TableCell>
                            </>
                          ) : (
                            <TableCell colSpan={6}>
                              <Skeleton className="h-4 w-full" />
                            </TableCell>
                          )}
                          <TableCell className="text-right" onClick={(e) => e.stopPropagation()}>
                            <Tooltip>
                              <TooltipTrigger asChild>
                                <Button
                                  variant="ghost"
                                  size="icon-sm"
                                  aria-label={`Add another ${h.symbol} lot`}
                                  onClick={() => setLotDialog({ open: true, symbol: h.symbol })}
                                >
                                  <Plus />
                                </Button>
                              </TooltipTrigger>
                              <TooltipContent>Add another {h.symbol} lot</TooltipContent>
                            </Tooltip>
                          </TableCell>
                        </TableRow>
                        {open && (
                          <TableRow className="hover:bg-transparent">
                            <TableCell colSpan={10} className="bg-muted/20 p-0">
                              <LotsTable
                                holding={h}
                                onEdit={(lot) => setLotDialog({ open: true, lot })}
                                onDelete={setDeletingLot}
                              />
                            </TableCell>
                          </TableRow>
                        )}
                      </Fragment>
                    )
                  })}
                </TableBody>
              </Table>
            </div>
          </>
        )}
      </div>

      <LotDialog
        open={lotDialog.open}
        onOpenChange={(o) => !o && setLotDialog({ open: false })}
        portfolioId={p.id}
        lot={lotDialog.open ? lotDialog.lot : undefined}
        symbol={lotDialog.open ? lotDialog.symbol : undefined}
      />
      <NameDialog
        open={dialog === 'rename'}
        onOpenChange={(o) => !o && setDialog(null)}
        title="Rename portfolio"
        initial={p.name}
        onSubmit={(name) => rename.mutateAsync({ id: p.id, name })}
      />
      <ConfirmDialog
        open={dialog === 'delete'}
        onOpenChange={(o) => !o && setDialog(null)}
        title={`Delete “${p.name}”?`}
        description={`This permanently removes the portfolio and its ${p.lots.length} lot${p.lots.length === 1 ? '' : 's'}.`}
        onConfirm={() => del.mutate(p.id, { onSuccess: () => navigate('/') })}
      />
      <ConfirmDialog
        open={deletingLot !== null}
        onOpenChange={(o) => !o && setDeletingLot(null)}
        title="Delete this lot?"
        description={
          deletingLot &&
          `${formatNumber(deletingLot.quantity)} ${deletingLot.symbol} @ ${formatMoney(deletingLot.unitCost, deletingLot.currency)}`
        }
        onConfirm={() => deletingLot && delLot.mutate(deletingLot.id)}
      />
    </>
  )
}

/** A holding's individual purchases, in the trading currency. */
function LotsTable({ holding, onEdit, onDelete }: { holding: Holding; onEdit: (l: Lot) => void; onDelete: (l: Lot) => void }) {
  const ccy = holding.currency
  return (
    <table className="w-full text-sm">
      <thead>
        <tr className="text-xs text-muted-foreground">
          <th className="py-2 pr-2 pl-14 text-left font-normal">Acquired</th>
          <th className="px-2 text-right font-normal">Quantity</th>
          <th className="px-2 text-right font-normal">Unit cost ({ccy})</th>
          <th className="px-2 text-right font-normal">Fees</th>
          <th className="px-2 text-right font-normal">Cost basis ({ccy})</th>
          <th className="px-2 text-left font-normal">Notes</th>
          <th className="w-24" />
        </tr>
      </thead>
      <tbody>
        {holding.lots.map((lot) => (
          <tr key={lot.id} className="border-t border-border/50">
            <td className="py-1.5 pr-2 pl-14 text-muted-foreground">{lot.acquiredOn ? formatDate(lot.acquiredOn) : '—'}</td>
            <td className="px-2 text-right tabular">{formatNumber(lot.quantity)}</td>
            <td className="px-2 text-right tabular">{formatMoney(lot.unitCost, ccy)}</td>
            <td className="px-2 text-right text-muted-foreground tabular">{lot.fixedCost !== '0' ? formatMoney(lot.fixedCost, ccy) : '—'}</td>
            <td className="px-2 text-right tabular">
              {formatMoney(Number(lot.quantity) * Number(lot.unitCost) + Number(lot.fixedCost), ccy)}
            </td>
            <td className="max-w-56 truncate px-2 text-muted-foreground">{lot.notes}</td>
            <td className="pr-2 text-right whitespace-nowrap">
              <Button variant="ghost" size="icon-sm" aria-label="Edit lot" onClick={() => onEdit(lot)}>
                <Pencil />
              </Button>
              <Button variant="ghost" size="icon-sm" aria-label="Delete lot" onClick={() => onDelete(lot)}>
                <Trash2 />
              </Button>
            </td>
          </tr>
        ))}
      </tbody>
    </table>
  )
}
