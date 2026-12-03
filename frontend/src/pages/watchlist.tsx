import { useState } from 'react'
import { useNavigate, useParams } from 'react-router'
import { toast } from 'sonner'
import { GripVertical, MoreHorizontal, Pencil, Trash2, X } from 'lucide-react'
import {
  DndContext,
  KeyboardSensor,
  PointerSensor,
  closestCenter,
  useSensor,
  useSensors,
  type DragEndEvent,
} from '@dnd-kit/core'
import { SortableContext, arrayMove, sortableKeyboardCoordinates, useSortable, verticalListSortingStrategy } from '@dnd-kit/sortable'
import { CSS } from '@dnd-kit/utilities'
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
import { ConfirmDialog } from '@/components/confirm-dialog'
import { NameDialog } from '@/components/name-dialog'
import { PageHeader } from '@/components/page-header'
import { SymbolPicker } from '@/components/symbol-picker'
import { Sparkline } from '@/components/charts'
import { ChangeAmount, ChangePercent, FlashPrice, MarketDot, RangeBar } from '@/components/market'
import { SymbolLink } from '@/components/symbol-link'
import { SortableHead } from '@/components/sortable-head'
import { assetClassLabel, formatCompact } from '@/lib/format'
import { useLive, useQuote } from '@/lib/live'
import { sortRows, useTableSort } from '@/lib/sort'
import { cn } from '@/lib/utils'
import {
  useAddWatchlistSymbol,
  useDeleteWatchlist,
  useRemoveWatchlistSymbol,
  useRenameWatchlist,
  useReorderWatchlistSymbols,
  useSparklines,
  useWatchlists,
} from '@/lib/queries'
import type { SymbolInfo } from '../../bindings/trackpf/internal/market'
import type { Quote } from '@bindings/engine'
import { NotFound } from './not-found'

const SORT_KEYS = ['symbol', 'price', 'change', 'percent', 'dayRange', 'range52', 'volume', 'marketCap'] as const
type SortKey = (typeof SORT_KEYS)[number]

/** Where price sits within [low, high] as 0..1; undefined when the range bar shows "—". */
function rangePosition(low: number, high: number, price: number) {
  if (!(high > low) || !price) return undefined
  return Math.min(1, Math.max(0, (price - low) / (high - low)))
}

function quoteSortValue(q: Quote | undefined, key: SortKey) {
  switch (key) {
    case 'symbol':
      return undefined // handled by the caller
    case 'price':
      return q?.price
    case 'change':
      return q?.change
    case 'percent':
      return q?.changePercent
    case 'dayRange':
      return q && rangePosition(q.dayLow, q.dayHigh, q.price)
    case 'range52':
      return q && rangePosition(q.low52, q.high52, q.price)
    // Zero means "not reported" (e.g. crypto volume, ETF market cap); sort it with the missing.
    case 'volume':
      return q?.volume || undefined
    case 'marketCap':
      return q?.marketCap || undefined
  }
}

export function WatchlistPage() {
  const id = Number(useParams().id)
  const navigate = useNavigate()
  const watchlists = useWatchlists()
  const add = useAddWatchlistSymbol()
  const remove = useRemoveWatchlistSymbol()
  const reorder = useReorderWatchlistSymbols()
  const rename = useRenameWatchlist()
  const del = useDeleteWatchlist()
  const [dialog, setDialog] = useState<'rename' | 'delete' | null>(null)
  const list0 = watchlists.data?.find((w) => w.id === id)
  const sparklines = useSparklines(list0?.items.map((i) => i.symbol) ?? [])
  const { sort, toggle: toggleSort } = useTableSort('watchlist', SORT_KEYS)
  // Only subscribe to every quote tick when a quote column drives the order.
  const quotes = useLive((s) => (sort && sort.key !== 'symbol' ? s.quotes : null))

  const sensors = useSensors(
    useSensor(PointerSensor, { activationConstraint: { distance: 4 } }),
    useSensor(KeyboardSensor, { coordinateGetter: sortableKeyboardCoordinates }),
  )

  if (watchlists.isPending) return <PageHeader title="" />
  const list = watchlists.data?.find((w) => w.id === id)
  if (!list) return <NotFound what="watchlist" />

  const items = sortRows(list.items, sort, (item, key) =>
    key === 'symbol' ? item.symbol : quoteSortValue(quotes?.[item.symbol], key as SortKey),
  )

  function onDragEnd(e: DragEndEvent) {
    if (!list || sort || !e.over || e.active.id === e.over.id) return
    const symbols = list.items.map((i) => i.symbol)
    const next = arrayMove(symbols, symbols.indexOf(String(e.active.id)), symbols.indexOf(String(e.over.id)))
    reorder.mutate({ id: list.id, symbols: next })
  }

  return (
    <>
      <PageHeader
        title={list.name}
        subtitle={`${list.items.length} symbol${list.items.length === 1 ? '' : 's'}`}
        actions={
          <>
            <SymbolPicker
              className="w-80"
              busy={add.isPending}
              onPick={(symbol) =>
                add.mutate(
                  { id: list.id, symbol },
                  { onSuccess: (info) => toast.success(`Added ${info.symbol}`, { description: info.name }) },
                )
              }
              placeholder="Add symbol…"
            />
            <DropdownMenu>
              <DropdownMenuTrigger asChild>
                <Button variant="ghost" size="icon" aria-label="Watchlist actions">
                  <MoreHorizontal />
                </Button>
              </DropdownMenuTrigger>
              <DropdownMenuContent align="end">
                <DropdownMenuItem onSelect={() => setDialog('rename')}>
                  <Pencil /> Rename
                </DropdownMenuItem>
                <DropdownMenuSeparator />
                <DropdownMenuItem variant="destructive" onSelect={() => setDialog('delete')}>
                  <Trash2 /> Delete watchlist
                </DropdownMenuItem>
              </DropdownMenuContent>
            </DropdownMenu>
          </>
        }
      />

      <div className="p-4">
        {list.items.length === 0 ? (
          <div className="flex flex-col items-center justify-center gap-2 rounded-xl border border-dashed py-20 text-center">
            <p className="font-medium">This watchlist is empty</p>
            <p className="text-sm text-muted-foreground">
              Search above for a stock, ETF, or crypto, e.g. <span className="font-mono">AAPL</span>,{' '}
              <span className="font-mono">VOO</span>, <span className="font-mono">BTC-USD</span>, or{' '}
              <span className="font-mono">BTC.CB</span> for Coinbase.
            </p>
          </div>
        ) : (
          <div className="rounded-xl border">
            <DndContext sensors={sensors} collisionDetection={closestCenter} onDragEnd={onDragEnd}>
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead className="w-8" />
                    <SortableHead sortKey="symbol" sort={sort} onSort={toggleSort} firstDir="asc">
                      Symbol
                    </SortableHead>
                    <SortableHead sortKey="price" sort={sort} onSort={toggleSort} align="right">
                      Price
                    </SortableHead>
                    <SortableHead sortKey="change" sort={sort} onSort={toggleSort} align="right">
                      Change
                    </SortableHead>
                    <SortableHead sortKey="percent" sort={sort} onSort={toggleSort} align="right">
                      %
                    </SortableHead>
                    <TableHead>Today</TableHead>
                    <SortableHead sortKey="dayRange" sort={sort} onSort={toggleSort}>
                      Day range
                    </SortableHead>
                    <SortableHead sortKey="range52" sort={sort} onSort={toggleSort}>
                      52-week
                    </SortableHead>
                    <SortableHead sortKey="volume" sort={sort} onSort={toggleSort} align="right">
                      Volume
                    </SortableHead>
                    <SortableHead sortKey="marketCap" sort={sort} onSort={toggleSort} align="right">
                      Mkt cap
                    </SortableHead>
                    <TableHead className="w-10" />
                  </TableRow>
                </TableHeader>
                <TableBody>
                  <SortableContext items={items.map((i) => i.symbol)} strategy={verticalListSortingStrategy}>
                    {items.map((item) => (
                      <SortableRow
                        key={item.symbol}
                        item={item}
                        dragDisabled={!!sort}
                        sparkline={sparklines.data?.[item.symbol]}
                        onRemove={() =>
                          remove.mutate(
                            { id: list.id, symbol: item.symbol },
                            {
                              onSuccess: () =>
                                toast(`Removed ${item.symbol}`, {
                                  action: { label: 'Undo', onClick: () => add.mutate({ id: list.id, symbol: item.symbol }) },
                                }),
                            },
                          )
                        }
                      />
                    ))}
                  </SortableContext>
                </TableBody>
              </Table>
            </DndContext>
          </div>
        )}
      </div>

      <NameDialog
        open={dialog === 'rename'}
        onOpenChange={(o) => !o && setDialog(null)}
        title="Rename watchlist"
        initial={list.name}
        onSubmit={(name) => rename.mutateAsync({ id: list.id, name })}
      />
      <ConfirmDialog
        open={dialog === 'delete'}
        onOpenChange={(o) => !o && setDialog(null)}
        title={`Delete “${list.name}”?`}
        description="The watchlist and its symbols will be removed. This can't be undone."
        onConfirm={() => del.mutate(list.id, { onSuccess: () => navigate('/') })}
      />
    </>
  )
}

function SortableRow({
  item,
  sparkline,
  dragDisabled,
  onRemove,
}: {
  item: SymbolInfo
  sparkline?: number[] | null
  dragDisabled: boolean
  onRemove: () => void
}) {
  const { attributes, listeners, setNodeRef, setActivatorNodeRef, transform, transition, isDragging } = useSortable({
    id: item.symbol,
    disabled: dragDisabled,
  })
  const q = useQuote(item.symbol)
  const meta = [item.exchange, assetClassLabel[item.assetClass] ?? item.assetClass].filter(Boolean).join(' · ')
  return (
    <TableRow
      ref={setNodeRef}
      style={{ transform: CSS.Translate.toString(transform), transition }}
      className={isDragging ? 'relative z-10 bg-muted shadow-lg' : undefined}
    >
      <TableCell className="pr-0">
        <button
          ref={setActivatorNodeRef}
          {...attributes}
          {...listeners}
          className={cn(
            'touch-none text-muted-foreground',
            dragDisabled ? 'cursor-not-allowed opacity-30' : 'cursor-grab hover:text-foreground active:cursor-grabbing',
          )}
          aria-label={`Reorder ${item.symbol}`}
          title={dragDisabled ? 'Clear the column sort to reorder manually' : undefined}
        >
          <GripVertical className="size-4" />
        </button>
      </TableCell>
      <TableCell className="max-w-72">
        <div className="flex items-center gap-2">
          <SymbolLink symbol={item.symbol} />
          {q && <MarketDot state={q.marketState} />}
        </div>
        <div className="truncate text-xs text-muted-foreground" title={`${item.name} · ${meta}`}>
          {item.name}
          {meta && <span className="opacity-70"> · {meta}</span>}
        </div>
      </TableCell>
      {q ? (
        <>
          <TableCell className="text-right font-medium">
            <FlashPrice symbol={item.symbol} value={q.price} />
            <span className="ml-1 font-mono text-[0.7rem] text-muted-foreground">{q.currency}</span>
          </TableCell>
          <TableCell className="text-right">
            <ChangeAmount value={q.change} digits={Math.abs(q.price) < 1 ? 6 : 2} />
          </TableCell>
          <TableCell className="text-right">
            <ChangePercent value={q.changePercent} />
          </TableCell>
          <TableCell className="py-1">
            <Sparkline values={sparkline} label={`${item.symbol} today`} />
          </TableCell>
          <TableCell>
            <RangeBar low={q.dayLow} high={q.dayHigh} value={q.price} label="Day range" />
          </TableCell>
          <TableCell>
            <RangeBar low={q.low52} high={q.high52} value={q.price} label="52-week range" />
          </TableCell>
          <TableCell className="text-right text-muted-foreground tabular">{formatCompact(q.volume)}</TableCell>
          <TableCell className="text-right text-muted-foreground tabular">{formatCompact(q.marketCap)}</TableCell>
        </>
      ) : (
        <TableCell colSpan={8}>
          <Skeleton className="h-4 w-full max-w-md" />
        </TableCell>
      )}
      <TableCell>
        <Button variant="ghost" size="icon-sm" onClick={onRemove} aria-label={`Remove ${item.symbol}`}>
          <X />
        </Button>
      </TableCell>
    </TableRow>
  )
}
