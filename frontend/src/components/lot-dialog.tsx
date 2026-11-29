import { useEffect, useState } from 'react'
import { Loader2, X } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Textarea } from '@/components/ui/textarea'
import { SymbolPicker } from '@/components/symbol-picker'
import { errorMessage } from '@/lib/errors'
import { formatMoney, todayISO } from '@/lib/format'
import { useAddLot, useUpdateLot } from '@/lib/queries'
import { SymbolService, type Lot, type LotInput } from '@bindings/services'
import type { SymbolInfo } from '../../bindings/trackpf/internal/market'

type Props = {
  open: boolean
  onOpenChange: (open: boolean) => void
  portfolioId: number
  /** Lot to edit; omit to add a new lot. */
  lot?: Lot
  /** Pre-selected symbol when adding (e.g. "add another lot of X"). */
  symbol?: string
}

export function LotDialog(props: Props) {
  return (
    <Dialog open={props.open} onOpenChange={props.onOpenChange}>
      <DialogContent className="sm:max-w-lg">{props.open && <LotForm {...props} />}</DialogContent>
    </Dialog>
  )
}

function LotForm({ onOpenChange, portfolioId, lot, symbol: presetSymbol }: Props) {
  const addLot = useAddLot()
  const updateLot = useUpdateLot()
  const initialSymbol = lot?.symbol ?? presetSymbol ?? ''
  const [info, setInfo] = useState<SymbolInfo | null>(null)
  const [resolving, setResolving] = useState(initialSymbol !== '')
  const [form, setForm] = useState<LotInput>({
    symbol: initialSymbol,
    quantity: lot?.quantity ?? '',
    unitCost: lot?.unitCost ?? '',
    fixedCost: lot && lot.fixedCost !== '0' ? lot.fixedCost : '',
    acquiredOn: lot?.acquiredOn ?? '',
    notes: lot?.notes ?? '',
  })
  const [error, setError] = useState('')
  const busy = addLot.isPending || updateLot.isPending

  async function resolve(symbol: string) {
    setResolving(true)
    setError('')
    try {
      const i = await SymbolService.Resolve(symbol)
      setInfo(i)
      setForm((f) => ({ ...f, symbol: i.symbol }))
    } catch (err) {
      setInfo(null)
      setForm((f) => ({ ...f, symbol: '' }))
      setError(errorMessage(err))
    } finally {
      setResolving(false)
    }
  }

  // Resolve the initial symbol (edit / preset) to show its name and currency.
  useEffect(() => {
    if (!initialSymbol) return
    SymbolService.Resolve(initialSymbol)
      .then((i) => setInfo(i))
      .catch((err) => setError(errorMessage(err)))
      .finally(() => setResolving(false))
  }, [initialSymbol])

  const set = (k: keyof LotInput) => (e: React.ChangeEvent<HTMLInputElement | HTMLTextAreaElement>) =>
    setForm((f) => ({ ...f, [k]: e.target.value }))

  const ccy = info?.currency ?? ''
  const qty = Number(form.quantity.replaceAll(',', ''))
  const unit = Number(form.unitCost.replaceAll(',', ''))
  const fees = Number((form.fixedCost || '0').replaceAll(',', ''))
  const total = qty * unit + fees
  const showTotal = ccy && Number.isFinite(total) && qty > 0 && form.unitCost !== ''

  async function submit(e: React.FormEvent) {
    e.preventDefault()
    setError('')
    try {
      if (lot) await updateLot.mutateAsync({ id: lot.id, lot: form })
      else await addLot.mutateAsync({ portfolioId, lot: form })
      onOpenChange(false)
    } catch (err) {
      setError(errorMessage(err))
    }
  }

  return (
    <form onSubmit={submit} className="grid gap-4">
      <DialogHeader>
        <DialogTitle>{lot ? 'Edit lot' : 'Add lot'}</DialogTitle>
        <DialogDescription>A purchase you still hold. Costs are in the asset's trading currency.</DialogDescription>
      </DialogHeader>

      <div className="grid gap-2">
        <Label>Symbol</Label>
        {resolving ? (
          <div className="flex h-9 items-center gap-2 rounded-md border px-3 text-sm text-muted-foreground">
            <Loader2 className="size-4 animate-spin" /> Looking up {form.symbol}…
          </div>
        ) : info ? (
          <div className="flex h-9 items-center gap-2 rounded-md border bg-muted/40 px-3 text-sm">
            <span className="font-mono font-semibold">{info.symbol}</span>
            <span className="min-w-0 flex-1 truncate text-muted-foreground">{info.name}</span>
            <span className="font-mono text-xs text-muted-foreground">{info.currency}</span>
            <Button
              type="button"
              variant="ghost"
              size="icon-xs"
              aria-label="Change symbol"
              onClick={() => {
                setInfo(null)
                setForm((f) => ({ ...f, symbol: '' }))
              }}
            >
              <X />
            </Button>
          </div>
        ) : (
          <SymbolPicker onPick={resolve} autoFocus />
        )}
      </div>

      <div className="grid grid-cols-2 gap-4">
        <div className="grid gap-2">
          <Label htmlFor="lot-qty">Quantity</Label>
          <Input id="lot-qty" inputMode="decimal" value={form.quantity} onChange={set('quantity')} placeholder="10" />
        </div>
        <div className="grid gap-2">
          <Label htmlFor="lot-unit">Unit cost{ccy && ` (${ccy})`}</Label>
          <Input id="lot-unit" inputMode="decimal" value={form.unitCost} onChange={set('unitCost')} placeholder="150.00" />
        </div>
        <div className="grid gap-2">
          <Label htmlFor="lot-fees">Fees{ccy && ` (${ccy})`}</Label>
          <Input id="lot-fees" inputMode="decimal" value={form.fixedCost} onChange={set('fixedCost')} placeholder="0" />
        </div>
        <div className="grid gap-2">
          <Label htmlFor="lot-date">Date acquired</Label>
          <Input id="lot-date" type="date" max={todayISO()} value={form.acquiredOn} onChange={set('acquiredOn')} />
        </div>
      </div>

      <div className="grid gap-2">
        <Label htmlFor="lot-notes">Notes</Label>
        <Textarea id="lot-notes" rows={2} value={form.notes} onChange={set('notes')} maxLength={1000} />
      </div>

      {showTotal && (
        <p className="text-sm text-muted-foreground">
          Cost basis <span className="font-medium text-foreground tabular-nums">{formatMoney(total, ccy)}</span>
        </p>
      )}
      {error && <p className="text-sm text-destructive">{error}</p>}

      <DialogFooter>
        <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
          Cancel
        </Button>
        <Button type="submit" disabled={busy || resolving || !info}>
          {busy && <Loader2 className="animate-spin" />}
          {lot ? 'Save' : 'Add lot'}
        </Button>
      </DialogFooter>
    </form>
  )
}
