import { useMemo, useState, type ReactNode } from 'react'
import { Area, CartesianGrid, ComposedChart, Line, ReferenceLine, ResponsiveContainer, Tooltip, XAxis, YAxis } from 'recharts'
import { Table2, LineChart as LineChartIcon } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { signClass, ChangePercent } from '@/components/market'
import { formatMoney, formatPrice, formatSignedMoney } from '@/lib/format'
import type { ChartRange } from '@/lib/queries'
import { cn } from '@/lib/utils'

// Chart conventions (dataviz skill): 2px lines, 10% area wash, solid hairline
// grid, crosshair tooltip listing every series, legend for ≥2 series, a table
// view for every chart, previous render kept (dimmed) while refetching.

export const PORTFOLIO_RANGES: ChartRange[] = ['1W', '1M', '3M', '6M', 'YTD', '1Y', '5Y']
export const SYMBOL_RANGES: ChartRange[] = ['1D', '1W', '1M', '3M', '6M', 'YTD', '1Y', '5Y']

export function RangeTabs({ value, onChange, ranges }: { value: ChartRange; onChange: (r: ChartRange) => void; ranges: ChartRange[] }) {
  return (
    <div role="tablist" aria-label="Time range" className="inline-flex rounded-lg bg-muted p-0.5">
      {ranges.map((r) => (
        <button
          key={r}
          role="tab"
          aria-selected={r === value}
          onClick={() => onChange(r)}
          className={cn(
            'rounded-md px-2.5 py-1 text-xs font-medium text-muted-foreground transition-colors hover:text-foreground',
            r === value && 'bg-background text-foreground shadow-sm',
          )}
        >
          {r}
        </button>
      ))}
    </div>
  )
}


function timeTick(range: ChartRange) {
  return (t: number) => {
    const d = new Date(t)
    if (range === '1D') return d.toLocaleTimeString(undefined, { hour: 'numeric', minute: '2-digit' })
    if (range === '1Y' || range === 'YTD' || range === '6M') return d.toLocaleDateString(undefined, { month: 'short', timeZone: 'UTC' })
    if (range === '5Y') return d.toLocaleDateString(undefined, { year: 'numeric', timeZone: 'UTC' })
    return d.toLocaleDateString(undefined, { month: 'short', day: 'numeric' })
  }
}

function tooltipDate(t: number, range: ChartRange) {
  const d = new Date(t)
  return range === '1D'
    ? d.toLocaleString(undefined, { month: 'short', day: 'numeric', hour: 'numeric', minute: '2-digit' })
    : d.toLocaleDateString(undefined, { weekday: 'short', year: 'numeric', month: 'short', day: 'numeric', timeZone: 'UTC' })
}

/**
 * Explicit ticks at calendar boundaries for long ranges (month starts, or
 * January for 5Y) so labels never repeat; short ranges let Recharts choose.
 */
function calendarTicks(points: { t: number }[], range: ChartRange): number[] | undefined {
  if (points.length < 2 || !['6M', 'YTD', '1Y', '5Y'].includes(range)) return undefined
  const start = new Date(points[0].t)
  const end = points[points.length - 1].t
  const ticks: number[] = []
  const d = new Date(Date.UTC(start.getUTCFullYear(), start.getUTCMonth() + 1, 1))
  while (d.getTime() <= end) {
    if (range !== '5Y' || d.getUTCMonth() === 0) ticks.push(d.getTime())
    d.setUTCMonth(d.getUTCMonth() + 1)
  }
  // 1Y has 12 month starts; thin to every other month if the chart is crowded.
  return range === '1Y' && ticks.length > 8 ? ticks.filter((_, i) => i % 2 === 0) : ticks
}

/** Compact axis money: $12K, €1.2M. */
function axisMoney(currency: string) {
  let fmt: Intl.NumberFormat
  try {
    fmt = new Intl.NumberFormat(undefined, { style: 'currency', currency, notation: 'compact', maximumFractionDigits: 1 })
  } catch {
    fmt = new Intl.NumberFormat(undefined, { notation: 'compact', maximumFractionDigits: 1 })
  }
  return (v: number) => fmt.format(v)
}

type TooltipRow = { key: 'area' | 'line'; color: string; label: string; value: string }

function ChartTooltip({ title, rows }: { title: string; rows: TooltipRow[] }) {
  return (
    <div className="rounded-lg border bg-popover px-3 py-2 text-xs shadow-md">
      <div className="mb-1 text-muted-foreground">{title}</div>
      {rows.map((r) => (
        <div key={r.label} className="flex items-center gap-2 py-0.5">
          <span className="inline-block h-0.5 w-3 rounded-full" style={{ background: r.color }} aria-hidden />
          <span className="font-semibold tabular text-foreground">{r.value}</span>
          <span className="text-muted-foreground">{r.label}</span>
        </div>
      ))}
    </div>
  )
}

function LegendItem({ kind, color, label }: { kind: 'area' | 'line'; color: string; label: string }) {
  return (
    <span className="inline-flex items-center gap-1.5 text-xs text-muted-foreground">
      {kind === 'area' ? (
        <span className="inline-block size-2.5 rounded-sm" style={{ background: color }} aria-hidden />
      ) : (
        <span className="inline-block h-0.5 w-3 rounded-full" style={{ background: color }} aria-hidden />
      )}
      {label}
    </span>
  )
}

/** Card shell: title, range change, controls row, chart or table body. */
function ChartCard({
  title,
  summary,
  controls,
  legend,
  loading,
  fetching,
  empty,
  chart,
  table,
}: {
  title: string
  summary?: ReactNode
  controls: ReactNode
  legend?: ReactNode
  loading: boolean
  fetching: boolean
  empty?: ReactNode
  chart: ReactNode
  table: ReactNode
}) {
  const [view, setView] = useState<'chart' | 'table'>('chart')
  return (
    <section className="rounded-xl border bg-card p-4">
      <div className="mb-3 flex flex-wrap items-start justify-between gap-3">
        <div>
          <h2 className="text-sm font-medium">{title}</h2>
          {summary && <div className="mt-0.5 text-sm">{summary}</div>}
        </div>
        <div className="flex items-center gap-2">
          {controls}
          <Button
            variant="ghost"
            size="icon-sm"
            onClick={() => setView(view === 'chart' ? 'table' : 'chart')}
            aria-label={view === 'chart' ? 'Show as table' : 'Show as chart'}
            title={view === 'chart' ? 'Show as table' : 'Show as chart'}
          >
            {view === 'chart' ? <Table2 /> : <LineChartIcon />}
          </Button>
        </div>
      </div>
      {loading ? (
        <Skeleton className="h-60 w-full" />
      ) : empty ? (
        <div className="flex h-60 items-center justify-center text-center text-sm text-muted-foreground">{empty}</div>
      ) : (
        <div className={cn('transition-opacity', fetching && 'opacity-50')}>
          {view === 'chart' ? (
            <>
              {chart}
              {legend && <div className="mt-2 flex gap-4">{legend}</div>}
            </>
          ) : (
            <div className="max-h-60 overflow-auto rounded-md border">{table}</div>
          )}
        </div>
      )}
    </section>
  )
}

export type ValuePoint = { t: number; value: number; cost: number }

/** Portfolio value over time with cost basis as context. */
export function ValueChart({
  points,
  currency,
  range,
  onRange,
  loading,
  fetching,
  missing,
  title = 'Value over time',
}: {
  points: ValuePoint[]
  currency: string
  range: ChartRange
  onRange: (r: ChartRange) => void
  loading: boolean
  fetching: boolean
  missing: string[]
  title?: string
}) {
  const money = useMemo(() => axisMoney(currency), [currency])
  const first = points[0]
  const last = points[points.length - 1]
  const change = first && last ? last.value - first.value : 0
  const changePct = first && first.value ? (change / first.value) * 100 : 0

  return (
    <ChartCard
      title={title}
      summary={
        first && last ? (
          <span className="flex flex-wrap items-center gap-2">
            <span className={cn('tabular', signClass(change))}>{formatSignedMoney(change, currency)}</span>
            <ChangePercent value={changePct} />
            <span className="text-muted-foreground">over {range === 'YTD' ? 'the year to date' : range}</span>
            {missing.length > 0 && <span className="text-xs text-muted-foreground">· excludes {missing.join(', ')} (no history)</span>}
          </span>
        ) : undefined
      }
      controls={<RangeTabs value={range} onChange={onRange} ranges={PORTFOLIO_RANGES} />}
      legend={
        <>
          <LegendItem kind="area" color="var(--chart-series)" label="Market value" />
          <LegendItem kind="line" color="var(--chart-context)" label="Cost basis" />
        </>
      }
      loading={loading && points.length === 0}
      fetching={fetching}
      empty={points.length === 0 ? 'No price history yet for these holdings.' : undefined}
      chart={
        <ResponsiveContainer width="100%" height={240}>
          <ComposedChart data={points} margin={{ top: 8, right: 8, bottom: 0, left: 0 }}>
            <CartesianGrid vertical={false} stroke="var(--chart-grid)" />
            <XAxis
              dataKey="t"
              type="number"
              scale="time"
              domain={['dataMin', 'dataMax']}
              tickFormatter={timeTick(range)}
              ticks={calendarTicks(points, range)}
              tick={{ fill: 'var(--muted-foreground)', fontSize: 11 }}
              axisLine={{ stroke: 'var(--chart-axis)' }}
              tickLine={false}
              minTickGap={40}
            />
            <YAxis
              tickFormatter={money}
              tick={{ fill: 'var(--muted-foreground)', fontSize: 11 }}
              axisLine={false}
              tickLine={false}
              width={64}
              domain={['auto', 'auto']}
            />
            <Tooltip
              cursor={{ stroke: 'var(--chart-axis)', strokeWidth: 1 }}
              isAnimationActive={false}
              content={({ active, payload }) => {
                const p = active && payload?.[0]?.payload as ValuePoint | undefined
                if (!p) return null
                return (
                  <ChartTooltip
                    title={tooltipDate(p.t, range)}
                    rows={[
                      { key: 'area', color: 'var(--chart-series)', label: 'Market value', value: formatMoney(p.value, currency) },
                      { key: 'line', color: 'var(--chart-context)', label: 'Cost basis', value: formatMoney(p.cost, currency) },
                    ]}
                  />
                )
              }}
            />
            <Area
              dataKey="value"
              type="monotone"
              stroke="var(--chart-series)"
              strokeWidth={2}
              fill="var(--chart-series)"
              fillOpacity={0.1}
              baseValue="dataMin"
              isAnimationActive={false}
              dot={false}
              activeDot={{ r: 4, fill: 'var(--chart-series)', stroke: 'var(--card)', strokeWidth: 2 }}
            />
            <Line
              dataKey="cost"
              type="stepAfter"
              stroke="var(--chart-context)"
              strokeWidth={2}
              dot={false}
              isAnimationActive={false}
              activeDot={{ r: 4, fill: 'var(--chart-context)', stroke: 'var(--card)', strokeWidth: 2 }}
            />
          </ComposedChart>
        </ResponsiveContainer>
      }
      table={
        <table className="w-full text-sm">
          <thead className="sticky top-0 bg-card text-xs text-muted-foreground">
            <tr>
              <th className="px-3 py-2 text-left font-normal">Date</th>
              <th className="px-3 py-2 text-right font-normal">Market value</th>
              <th className="px-3 py-2 text-right font-normal">Cost basis</th>
              <th className="px-3 py-2 text-right font-normal">Gain</th>
            </tr>
          </thead>
          <tbody>
            {[...points].reverse().map((p) => (
              <tr key={p.t} className="border-t border-border/50">
                <td className="px-3 py-1.5 text-muted-foreground">{tooltipDate(p.t, range)}</td>
                <td className="px-3 text-right tabular">{formatMoney(p.value, currency)}</td>
                <td className="px-3 text-right tabular">{formatMoney(p.cost, currency)}</td>
                <td className={cn('px-3 text-right tabular', signClass(p.value - p.cost))}>{formatSignedMoney(p.value - p.cost, currency)}</td>
              </tr>
            ))}
          </tbody>
        </table>
      }
    />
  )
}

/** Single-series price chart for a symbol; 1D shows the previous close as reference. */
export function PriceChart({
  points,
  currency,
  prevClose,
  range,
  onRange,
  loading,
  fetching,
  error,
}: {
  points: { t: number; v: number }[]
  currency: string
  prevClose: number
  range: ChartRange
  onRange: (r: ChartRange) => void
  loading: boolean
  fetching: boolean
  error?: string
}) {
  const first = range === '1D' && prevClose ? prevClose : points[0]?.v
  const last = points[points.length - 1]?.v
  const change = first !== undefined && last !== undefined ? last - first : 0
  const changePct = first ? (change / first) * 100 : 0
  return (
    <ChartCard
      title="Price"
      summary={
        first !== undefined && last !== undefined ? (
          <span className="flex items-center gap-2">
            <span className={cn('tabular', signClass(change))}>{formatSignedMoney(change, currency)}</span>
            <ChangePercent value={changePct} />
            <span className="text-muted-foreground">{range === '1D' ? 'today' : `over ${range}`}</span>
          </span>
        ) : undefined
      }
      controls={<RangeTabs value={range} onChange={onRange} ranges={SYMBOL_RANGES} />}
      loading={loading && points.length === 0}
      fetching={fetching}
      empty={error ? error : points.length === 0 ? 'No price history available.' : undefined}
      chart={
        <ResponsiveContainer width="100%" height={260}>
          <ComposedChart data={points} margin={{ top: 8, right: 8, bottom: 0, left: 0 }}>
            <CartesianGrid vertical={false} stroke="var(--chart-grid)" />
            <XAxis
              dataKey="t"
              type="number"
              scale="time"
              domain={['dataMin', 'dataMax']}
              tickFormatter={timeTick(range)}
              ticks={calendarTicks(points, range)}
              tick={{ fill: 'var(--muted-foreground)', fontSize: 11 }}
              axisLine={{ stroke: 'var(--chart-axis)' }}
              tickLine={false}
              minTickGap={40}
            />
            <YAxis
              tickFormatter={(v: number) => formatPrice(v)}
              tick={{ fill: 'var(--muted-foreground)', fontSize: 11 }}
              axisLine={false}
              tickLine={false}
              width={64}
              domain={['auto', 'auto']}
            />
            {range === '1D' && prevClose > 0 && (
              <ReferenceLine
                y={prevClose}
                stroke="var(--chart-axis)"
                label={{ value: 'Prev close', position: 'insideTopLeft', fill: 'var(--muted-foreground)', fontSize: 11 }}
              />
            )}
            <Tooltip
              cursor={{ stroke: 'var(--chart-axis)', strokeWidth: 1 }}
              isAnimationActive={false}
              content={({ active, payload }) => {
                const p = active && (payload?.[0]?.payload as { t: number; v: number } | undefined)
                if (!p) return null
                return (
                  <ChartTooltip
                    title={tooltipDate(p.t, range)}
                    rows={[{ key: 'area', color: 'var(--chart-series)', label: 'Price', value: formatMoney(p.v, currency) }]}
                  />
                )
              }}
            />
            <Area
              dataKey="v"
              type="monotone"
              stroke="var(--chart-series)"
              strokeWidth={2}
              fill="var(--chart-series)"
              fillOpacity={0.1}
              baseValue="dataMin"
              isAnimationActive={false}
              dot={false}
              activeDot={{ r: 4, fill: 'var(--chart-series)', stroke: 'var(--card)', strokeWidth: 2 }}
            />
          </ComposedChart>
        </ResponsiveContainer>
      }
      table={
        <table className="w-full text-sm">
          <thead className="sticky top-0 bg-card text-xs text-muted-foreground">
            <tr>
              <th className="px-3 py-2 text-left font-normal">{range === '1D' ? 'Time' : 'Date'}</th>
              <th className="px-3 py-2 text-right font-normal">Price</th>
            </tr>
          </thead>
          <tbody>
            {[...points].reverse().map((p) => (
              <tr key={p.t} className="border-t border-border/50">
                <td className="px-3 py-1.5 text-muted-foreground">{tooltipDate(p.t, range)}</td>
                <td className="px-3 text-right tabular">{formatMoney(p.v, currency)}</td>
              </tr>
            ))}
          </tbody>
        </table>
      }
    />
  )
}

/**
 * Inline trend for tables: de-emphasis line, a hairline at the first value
 * (previous close), and an end dot colored by direction.
 */
export function Sparkline({ values, width = 96, height = 28, label }: { values?: number[] | null; width?: number; height?: number; label: string }) {
  if (!values || values.length < 2) return <span className="inline-block" style={{ width, height }} />
  const min = Math.min(...values)
  const max = Math.max(...values)
  const pad = 3
  const x = (i: number) => pad + (i / (values.length - 1)) * (width - pad * 2)
  const y = (v: number) => (max === min ? height / 2 : pad + (1 - (v - min) / (max - min)) * (height - pad * 2))
  const d = values.map((v, i) => `${i ? 'L' : 'M'}${x(i).toFixed(1)},${y(v).toFixed(1)}`).join('')
  const lastV = values[values.length - 1]
  const up = lastV >= values[0]
  return (
    <svg width={width} height={height} role="img" aria-label={`${label}: ${up ? 'up' : 'down'} ${formatPrice(Math.abs(lastV - values[0]))} today`}>
      <line x1={pad} x2={width - pad} y1={y(values[0])} y2={y(values[0])} stroke="var(--chart-grid)" strokeWidth={1} />
      <path d={d} fill="none" stroke="var(--chart-context)" strokeWidth={1.5} strokeLinejoin="round" strokeLinecap="round" />
      <circle cx={x(values.length - 1)} cy={y(lastV)} r={3} fill={up ? 'var(--gain)' : 'var(--loss)'} stroke="var(--card)" strokeWidth={1.5} />
    </svg>
  )
}

export type AllocationItem = { label: string; sublabel?: string; value: number; weight: number }

/** Ranked horizontal bars (one hue), largest first; tail folded into "Other". */
export function AllocationBars({ title, items, currency, max = 8 }: { title: string; items: AllocationItem[]; currency: string; max?: number }) {
  const sorted = [...items].sort((a, b) => b.value - a.value)
  const shown = sorted.length > max ? sorted.slice(0, max - 1) : sorted
  if (sorted.length > max) {
    const rest = sorted.slice(max - 1)
    shown.push({
      label: `Other (${rest.length})`,
      value: rest.reduce((s, i) => s + i.value, 0),
      weight: rest.reduce((s, i) => s + i.weight, 0),
    })
  }
  const top = Math.max(...shown.map((i) => i.weight), 1)
  return (
    <section className="rounded-xl border bg-card p-4">
      <h2 className="mb-3 text-sm font-medium">{title}</h2>
      {shown.length === 0 ? (
        <div className="py-6 text-center text-sm text-muted-foreground">Nothing to show yet.</div>
      ) : (
        <ul className="grid gap-2.5">
          {shown.map((i) => (
            <li key={i.label} className="grid grid-cols-[7rem_1fr_auto] items-center gap-3 text-sm">
              <span className="min-w-0 truncate" title={i.sublabel ? `${i.label} · ${i.sublabel}` : i.label}>
                {i.label}
              </span>
              <span className="h-2.5" aria-hidden>
                <span
                  className="block h-full rounded-r-[4px] bg-chart-series"
                  style={{ width: `${Math.max(1, (i.weight / top) * 100)}%` }}
                />
              </span>
              <span className="w-28 text-right text-xs tabular">
                <span className="font-medium">{i.weight.toFixed(1)}%</span>
                <span className="ml-2 text-muted-foreground">{formatMoney(i.value, currency).replace(/\.\d+$/, '')}</span>
              </span>
            </li>
          ))}
        </ul>
      )}
    </section>
  )
}

