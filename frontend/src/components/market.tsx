import type { ReactNode } from 'react'
import NumberFlow, { type Format } from '@number-flow/react'
import { Skeleton } from '@/components/ui/skeleton'
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip'
import { formatPercent, formatPrice } from '@/lib/format'
import { useTick } from '@/lib/live'
import { cn } from '@/lib/utils'

export const signClass = (n: number) => (n > 0 ? 'text-gain' : n < 0 ? 'text-loss' : 'text-muted-foreground')

/** A price that briefly flashes green/red when it ticks up/down. */
export function FlashPrice({ symbol, value, currency, className }: { symbol: string; value: number; currency?: string; className?: string }) {
  const tick = useTick(symbol)
  return (
    <span
      // Changing key restarts the CSS animation on every tick.
      key={tick?.at ?? 0}
      className={cn('-mx-1 rounded px-1 tabular', tick && (tick.dir > 0 ? 'flash-up' : 'flash-down'), className)}
    >
      {formatPrice(value, currency)}
    </span>
  )
}

/** "▲ 1.23%" in gain/loss color; color is never the only cue. */
export function ChangePercent({ value, className }: { value: number; className?: string }) {
  return (
    <span className={cn('tabular whitespace-nowrap', signClass(value), className)}>
      <span aria-hidden className="mr-0.5 text-[0.7em]">
        {value > 0 ? '▲' : value < 0 ? '▼' : ''}
      </span>
      {formatPercent(value).replace(/^[+-]/, '')}
    </span>
  )
}

export function ChangeAmount({ value, digits = 2, className }: { value: number; digits?: number; className?: string }) {
  const s = Math.abs(value).toLocaleString(undefined, { minimumFractionDigits: digits, maximumFractionDigits: digits })
  return <span className={cn('tabular whitespace-nowrap', signClass(value), className)}>{value > 0 ? `+${s}` : value < 0 ? `−${s}` : s}</span>
}

/** Where value sits between low and high (day range, 52-week range). */
export function RangeBar({ low, high, value, label }: { low: number; high: number; value: number; label: string }) {
  if (!(high > low) || !value) return <span className="text-muted-foreground">—</span>
  const pct = Math.min(100, Math.max(0, ((value - low) / (high - low)) * 100))
  return (
    <Tooltip>
      <TooltipTrigger asChild>
        <div className="flex w-24 flex-col gap-1" aria-label={`${label}: ${formatPrice(low)} – ${formatPrice(high)}`}>
          <div className="relative h-1 rounded-full bg-muted">
            <div className="absolute top-1/2 size-2 -translate-x-1/2 -translate-y-1/2 rounded-full bg-foreground" style={{ left: `${pct}%` }} />
          </div>
        </div>
      </TooltipTrigger>
      <TooltipContent className="tabular">
        {label}: {formatPrice(low)} – {formatPrice(high)}
      </TooltipContent>
    </Tooltip>
  )
}

const stateLabel: Record<string, string> = { open: 'Market open', extended: 'Extended hours', closed: 'Market closed' }

export function MarketDot({ state }: { state: string }) {
  return (
    <Tooltip>
      <TooltipTrigger asChild>
        <span
          className={cn(
            'inline-block size-1.5 shrink-0 rounded-full',
            state === 'open' ? 'bg-gain' : state === 'extended' ? 'bg-amber-500' : 'bg-muted-foreground/40',
          )}
          aria-label={stateLabel[state] ?? state}
        />
      </TooltipTrigger>
      <TooltipContent>{stateLabel[state] ?? state}</TooltipContent>
    </Tooltip>
  )
}

/** Headline number with animated digits. */
export function StatCard({
  label,
  value,
  currency,
  delta,
  deltaPercent,
  loading,
  hint,
  colorValue,
}: {
  label: string
  value: number
  currency: string
  delta?: number
  deltaPercent?: number
  loading?: boolean
  hint?: ReactNode
  /** Color the headline by its sign (for gain/loss figures). */
  colorValue?: boolean
}) {
  const money = safeCurrencyFormat(currency)
  return (
    <div className="rounded-xl border bg-card p-4">
      <div className="text-xs font-medium text-muted-foreground">{label}</div>
      {loading ? (
        <>
          <Skeleton className="mt-2 h-7 w-32" />
          {hint && <div className="mt-2 text-xs text-muted-foreground">{hint}</div>}
        </>
      ) : (
        <>
          <div className={cn('mt-1 text-2xl font-semibold tracking-tight tabular', colorValue && signClass(value))}>
            <NumberFlow value={value} format={colorValue ? { ...money, signDisplay: 'exceptZero' } : money} />
          </div>
          {(delta !== undefined || deltaPercent !== undefined) && (
            <div className="mt-1 flex items-center gap-2 text-sm">
              {delta !== undefined && (
                <NumberFlow value={delta} format={{ ...money, signDisplay: 'exceptZero' }} className={signClass(delta)} />
              )}
              {deltaPercent !== undefined && <ChangePercent value={deltaPercent} />}
            </div>
          )}
        </>
      )}
    </div>
  )
}

/** Intl currency options, falling back for minor-unit codes like GBp. */
function safeCurrencyFormat(currency: string): Format {
  try {
    new Intl.NumberFormat(undefined, { style: 'currency', currency })
    if (currency === currency.toUpperCase()) return { style: 'currency', currency, maximumFractionDigits: 2, minimumFractionDigits: 2 }
  } catch {
    /* fall through */
  }
  return { maximumFractionDigits: 2, minimumFractionDigits: 2 }
}
