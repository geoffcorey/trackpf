import { Fragment, useMemo, useState } from 'react'
import { useNavigate, useParams } from 'react-router'
import { MoreHorizontal, Pencil, Plus, Trash2 } from 'lucide-react'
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
import { ConfirmDialog } from '@/components/confirm-dialog'
import { LotDialog } from '@/components/lot-dialog'
import { NameDialog } from '@/components/name-dialog'
import { PageHeader } from '@/components/page-header'
import { formatDate, formatMoney, formatNumber } from '@/lib/format'
import { useDeleteLot, useDeletePortfolio, usePortfolio, useRenamePortfolio } from '@/lib/queries'
import type { Lot } from '@bindings/services'
import { NotFound } from './not-found'

type Holding = {
  symbol: string
  name: string
  currency: string
  quantity: number
  costBasis: number
  lots: Lot[]
}

/** Groups lots by symbol. Totals are for display; Go does the real valuation. */
function groupLots(lots: Lot[]): Holding[] {
  const bySymbol = new Map<string, Holding>()
  for (const lot of lots) {
    let h = bySymbol.get(lot.symbol)
    if (!h) {
      h = { symbol: lot.symbol, name: lot.name, currency: lot.currency, quantity: 0, costBasis: 0, lots: [] }
      bySymbol.set(lot.symbol, h)
    }
    const q = Number(lot.quantity)
    h.quantity += q
    h.costBasis += q * Number(lot.unitCost) + Number(lot.fixedCost)
    h.lots.push(lot)
  }
  return [...bySymbol.values()].sort((a, b) => a.symbol.localeCompare(b.symbol))
}

type LotDialogState = { open: false } | { open: true; lot?: Lot; symbol?: string }

export function PortfolioPage() {
  const id = Number(useParams().id)
  const navigate = useNavigate()
  const portfolio = usePortfolio(id)
  const rename = useRenamePortfolio()
  const del = useDeletePortfolio()
  const delLot = useDeleteLot()
  const [dialog, setDialog] = useState<'rename' | 'delete' | null>(null)
  const [lotDialog, setLotDialog] = useState<LotDialogState>({ open: false })
  const [deletingLot, setDeletingLot] = useState<Lot | null>(null)
  const holdings = useMemo(() => groupLots(portfolio.data?.lots ?? []), [portfolio.data])

  if (portfolio.isPending)
    return (
      <>
        <PageHeader title={<Skeleton className="h-5 w-40" />} />
        <div className="space-y-2 p-4">
          <Skeleton className="h-10" />
          <Skeleton className="h-10" />
        </div>
      </>
    )
  if (!portfolio.data) return <NotFound what="portfolio" />
  const p = portfolio.data

  return (
    <>
      <PageHeader
        title={p.name}
        subtitle={`${holdings.length} holding${holdings.length === 1 ? '' : 's'} · ${p.lots.length} lot${p.lots.length === 1 ? '' : 's'}`}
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

      <div className="p-4">
        {holdings.length === 0 ? (
          <div className="flex flex-col items-center justify-center gap-3 rounded-xl border border-dashed py-20 text-center">
            <p className="font-medium">No lots yet</p>
            <p className="max-w-md text-sm text-muted-foreground">
              Add each purchase you hold: symbol, quantity, and what you paid per share. Live values arrive in the next update.
            </p>
            <Button onClick={() => setLotDialog({ open: true })}>
              <Plus /> Add your first lot
            </Button>
          </div>
        ) : (
          <div className="rounded-xl border">
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>Symbol</TableHead>
                  <TableHead className="text-right">Quantity</TableHead>
                  <TableHead className="text-right">Avg / unit cost</TableHead>
                  <TableHead className="text-right">Fees</TableHead>
                  <TableHead className="text-right">Cost basis</TableHead>
                  <TableHead>Acquired</TableHead>
                  <TableHead className="w-20" />
                </TableRow>
              </TableHeader>
              <TableBody>
                {holdings.map((h) => (
                  <Fragment key={h.symbol}>
                    <TableRow className="bg-muted/30 hover:bg-muted/50">
                      <TableCell>
                        <div className="flex items-baseline gap-2">
                          <span className="font-mono font-semibold">{h.symbol}</span>
                          <span className="max-w-64 truncate text-sm text-muted-foreground">{h.name}</span>
                          {h.lots.length > 1 && (
                            <span className="shrink-0 text-xs text-muted-foreground">· {h.lots.length} lots</span>
                          )}
                        </div>
                      </TableCell>
                      <TableCell className="text-right font-medium tabular-nums">{formatNumber(h.quantity)}</TableCell>
                      <TableCell className="text-right tabular-nums">
                        {h.quantity > 0 && formatMoney(h.costBasis / h.quantity, h.currency)}
                      </TableCell>
                      <TableCell />
                      <TableCell className="text-right font-medium tabular-nums">{formatMoney(h.costBasis, h.currency)}</TableCell>
                      <TableCell />
                      <TableCell className="text-right">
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
                    {h.lots.map((lot) => (
                      <TableRow key={lot.id} className="text-sm">
                        <TableCell className="pl-8 text-muted-foreground">
                          {lot.notes ? <span className="block max-w-64 truncate">{lot.notes}</span> : <span>Lot</span>}
                        </TableCell>
                        <TableCell className="text-right tabular-nums">{formatNumber(lot.quantity)}</TableCell>
                        <TableCell className="text-right tabular-nums">{formatMoney(lot.unitCost, lot.currency)}</TableCell>
                        <TableCell className="text-right text-muted-foreground tabular-nums">
                          {lot.fixedCost !== '0' ? formatMoney(lot.fixedCost, lot.currency) : '—'}
                        </TableCell>
                        <TableCell className="text-right tabular-nums">
                          {formatMoney(Number(lot.quantity) * Number(lot.unitCost) + Number(lot.fixedCost), lot.currency)}
                        </TableCell>
                        <TableCell className="text-muted-foreground">{lot.acquiredOn ? formatDate(lot.acquiredOn) : '—'}</TableCell>
                        <TableCell className="text-right whitespace-nowrap">
                          <Button variant="ghost" size="icon-sm" aria-label="Edit lot" onClick={() => setLotDialog({ open: true, lot })}>
                            <Pencil />
                          </Button>
                          <Button variant="ghost" size="icon-sm" aria-label="Delete lot" onClick={() => setDeletingLot(lot)}>
                            <Trash2 />
                          </Button>
                        </TableCell>
                      </TableRow>
                    ))}
                  </Fragment>
                ))}
              </TableBody>
            </Table>
          </div>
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
