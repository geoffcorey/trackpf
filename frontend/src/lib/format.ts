/**
 * Display formatting. Stored amounts are canonical decimal strings; converting
 * to Number here is for display only.
 */

const numberFmt = new Intl.NumberFormat(undefined, { maximumFractionDigits: 8 })

export function formatNumber(value: string | number): string {
  const n = typeof value === 'number' ? value : Number(value)
  return Number.isFinite(n) ? numberFmt.format(n) : String(value)
}

const moneyFmts = new Map<string, Intl.NumberFormat>()

/**
 * Formats an amount in a currency. Yahoo reports some listings in minor units
 * with lower-case codes (GBp = pence, ZAc = cents, ILA = agorot); Intl would
 * treat "GBp" as pounds, so those are shown as a plain number plus the code.
 */
export function formatMoney(value: string | number, currency: string): string {
  const n = typeof value === 'number' ? value : Number(value)
  if (!Number.isFinite(n)) return String(value)
  if (!currency || currency !== currency.toUpperCase() || currency === 'ILA') {
    return `${formatNumber(n)} ${currency}`.trim()
  }
  let fmt = moneyFmts.get(currency)
  if (!fmt) {
    try {
      fmt = new Intl.NumberFormat(undefined, { style: 'currency', currency, maximumFractionDigits: n !== 0 && Math.abs(n) < 1 ? 6 : 2 })
    } catch {
      return `${formatNumber(n)} ${currency}`
    }
    if (Math.abs(n) >= 1) moneyFmts.set(currency, fmt)
  }
  return fmt.format(n)
}

export function formatDate(iso: string): string {
  if (!iso) return ''
  const [y, m, d] = iso.split('-').map(Number)
  return new Date(y, m - 1, d).toLocaleDateString(undefined, { year: 'numeric', month: 'short', day: 'numeric' })
}

export function todayISO(): string {
  const d = new Date()
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`
}

export const assetClassLabel: Record<string, string> = {
  stock: 'Stock',
  etf: 'ETF',
  fund: 'Fund',
  crypto: 'Crypto',
  future: 'Future',
  index: 'Index',
  currency: 'FX',
}

const compactFmt = new Intl.NumberFormat(undefined, { notation: 'compact', maximumFractionDigits: 2 })

/** 1234567 → "1.23M" (volume, market cap). Empty for zero/unknown. */
export function formatCompact(n: number): string {
  return n ? compactFmt.format(n) : ''
}

const pctFmt = new Intl.NumberFormat(undefined, { minimumFractionDigits: 2, maximumFractionDigits: 2, signDisplay: 'exceptZero' })

/** 1.234 → "+1.23%" */
export function formatPercent(pct: number): string {
  return `${pctFmt.format(pct)}%`
}

/** Price with precision suited to its magnitude (crypto under $1 needs more digits). */
export function formatPrice(n: number, currency?: string): string {
  if (currency) return formatMoney(n, currency)
  const digits = n !== 0 && Math.abs(n) < 1 ? 6 : 2
  return n.toLocaleString(undefined, { minimumFractionDigits: 2, maximumFractionDigits: digits })
}

/** Signed money: +$12.34 / −$5.00 */
export function formatSignedMoney(n: number, currency: string): string {
  const s = formatMoney(Math.abs(n), currency)
  return n > 0 ? `+${s}` : n < 0 ? `−${s}` : s
}

export function timeAgo(ms: number, now = Date.now()): string {
  const s = Math.max(0, Math.round((now - ms) / 1000))
  if (s < 5) return 'just now'
  if (s < 60) return `${s}s ago`
  const m = Math.round(s / 60)
  if (m < 60) return `${m}m ago`
  const h = Math.round(m / 60)
  return h < 24 ? `${h}h ago` : `${Math.round(h / 24)}d ago`
}
