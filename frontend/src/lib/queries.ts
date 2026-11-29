import { useEffect } from 'react'
import { useMutation, useQuery, useQueryClient, type QueryClient } from '@tanstack/react-query'
import { Events } from '@wailsio/runtime'
import { toast } from 'sonner'
import { DataChanged } from '../../bindings/events'
import {
  PortfolioService,
  SettingsService,
  SymbolService,
  WatchlistService,
  type Lot,
  type LotInput,
  type Portfolio as PortfolioDTO,
  type Settings,
  type Watchlist as WatchlistDTO,
} from '@bindings/services'
import type { SymbolInfo } from '../../bindings/trackpf/internal/market'
import { HistoryService } from '@bindings/history'
import { errorMessage } from './errors'

export const keys = {
  settings: ['settings'] as const,
  currencies: ['currencies'] as const,
  watchlists: ['watchlists'] as const,
  portfolios: ['portfolios'] as const,
  portfolio: (id: number) => ['portfolio', id] as const,
  search: (q: string) => ['symbol-search', q] as const,
}

// Generated types allow null for Go slices; normalize so components needn't check.
const arr = <T,>(v: T[] | null | undefined): T[] => v ?? []

export type Watchlist = Omit<WatchlistDTO, 'items'> & { items: SymbolInfo[] }
export type Portfolio = Omit<PortfolioDTO, 'lots'> & { lots: Lot[] }
const normWatchlist = (w: WatchlistDTO): Watchlist => ({ ...w, items: arr(w.items) })
const normPortfolio = (p: PortfolioDTO): Portfolio => ({ ...p, lots: arr(p.lots) })

export const useSettings = () => useQuery({ queryKey: keys.settings, queryFn: () => SettingsService.Get() })
export const useCurrencies = () =>
  useQuery({ queryKey: keys.currencies, queryFn: async () => arr(await SettingsService.Currencies()), staleTime: Infinity })
export const useWatchlists = () =>
  useQuery({ queryKey: keys.watchlists, queryFn: async () => arr(await WatchlistService.List()).map(normWatchlist) })
export const usePortfolios = () =>
  useQuery({ queryKey: keys.portfolios, queryFn: async () => arr(await PortfolioService.List()) })
export const usePortfolio = (id: number) =>
  useQuery({ queryKey: keys.portfolio(id), queryFn: async () => normPortfolio(await PortfolioService.Get(id)), enabled: Number.isFinite(id) })

export function useSymbolSearch(query: string) {
  const q = query.trim()
  return useQuery({
    queryKey: keys.search(q.toLowerCase()),
    queryFn: async () => arr(await SymbolService.Search(q)),
    enabled: q.length > 0,
    staleTime: 5 * 60_000,
    placeholderData: (prev) => prev,
  })
}

function invalidateKind(qc: QueryClient, kind: string) {
  if (kind === 'watchlists') qc.invalidateQueries({ queryKey: keys.watchlists })
  if (kind === 'portfolios') {
    qc.invalidateQueries({ queryKey: keys.portfolios })
    qc.invalidateQueries({ queryKey: ['portfolio'] })
  }
  if (kind === 'settings') qc.invalidateQueries({ queryKey: keys.settings })
}

/** Refetch whatever the Go side reports as changed (see main.go EventDataChanged). */
export function useDataChangedEvents() {
  const qc = useQueryClient()
  useEffect(() => Events.On(DataChanged, (ev) => invalidateKind(qc, ev.data)), [qc])
}

/** Mutation helper: invalidates `kind` on success and toasts errors unless `silent`. */
function useAction<A, R>(fn: (a: A) => Promise<R>, kind: string, opts?: { silent?: boolean }) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: fn,
    onSuccess: () => invalidateKind(qc, kind),
    onError: (err) => {
      if (!opts?.silent) toast.error(errorMessage(err))
    },
  })
}

// Settings
export const useUpdateSettings = () => useAction((s: Settings) => SettingsService.Update(s), 'settings', { silent: true })

// Watchlists
export const useCreateWatchlist = () => useAction((name: string) => WatchlistService.Create(name), 'watchlists', { silent: true })
export const useRenameWatchlist = () =>
  useAction((a: { id: number; name: string }) => WatchlistService.Rename(a.id, a.name), 'watchlists', { silent: true })
export const useDeleteWatchlist = () => useAction((id: number) => WatchlistService.Delete(id), 'watchlists')
export const useAddWatchlistSymbol = () =>
  useAction((a: { id: number; symbol: string }) => WatchlistService.AddSymbol(a.id, a.symbol), 'watchlists')
export const useRemoveWatchlistSymbol = () =>
  useAction((a: { id: number; symbol: string }) => WatchlistService.RemoveSymbol(a.id, a.symbol), 'watchlists')

/** Reorders symbols optimistically so drag-and-drop feels instant. */
export function useReorderWatchlistSymbols() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (a: { id: number; symbols: string[] }) => WatchlistService.ReorderSymbols(a.id, a.symbols),
    onMutate: async ({ id, symbols }) => {
      await qc.cancelQueries({ queryKey: keys.watchlists })
      const prev = qc.getQueryData<Watchlist[]>(keys.watchlists)
      qc.setQueryData<Watchlist[]>(keys.watchlists, (lists) =>
        lists?.map((w) =>
          w.id !== id ? w : { ...w, items: symbols.map((s) => w.items.find((i) => i.symbol === s)!).filter(Boolean) },
        ),
      )
      return { prev }
    },
    onError: (err, _vars, ctx) => {
      if (ctx?.prev) qc.setQueryData(keys.watchlists, ctx.prev)
      toast.error(errorMessage(err))
    },
    onSettled: () => qc.invalidateQueries({ queryKey: keys.watchlists }),
  })
}

// Portfolios
export const useCreatePortfolio = () => useAction((name: string) => PortfolioService.Create(name), 'portfolios', { silent: true })
export const useRenamePortfolio = () =>
  useAction((a: { id: number; name: string }) => PortfolioService.Rename(a.id, a.name), 'portfolios', { silent: true })
export const useDeletePortfolio = () => useAction((id: number) => PortfolioService.Delete(id), 'portfolios')
export const useAddLot = () =>
  useAction((a: { portfolioId: number; lot: LotInput }) => PortfolioService.AddLot(a.portfolioId, a.lot), 'portfolios', { silent: true })
export const useUpdateLot = () =>
  useAction((a: { id: number; lot: LotInput }) => PortfolioService.UpdateLot(a.id, a.lot), 'portfolios', { silent: true })
export const useDeleteLot = () => useAction((id: number) => PortfolioService.DeleteLot(id), 'portfolios')


// ---- history (charts) ----

export type ChartRange = '1D' | '1W' | '1M' | '3M' | '6M' | 'YTD' | '1Y' | '5Y'

export const usePortfolioHistory = (portfolioId: number, range: ChartRange) =>
  useQuery({
    queryKey: ['portfolio-history', portfolioId, range],
    queryFn: async () => {
      const c = await HistoryService.PortfolioHistory(portfolioId, range)
      return { ...c, points: c.points ?? [], missing: c.missing ?? [] }
    },
    placeholderData: (prev) => prev, // keep the frame while a new range loads
    staleTime: 5 * 60_000,
  })

export const useSymbolChart = (symbol: string, range: ChartRange) =>
  useQuery({
    queryKey: ['symbol-chart', symbol, range],
    queryFn: async () => {
      const c = await HistoryService.SymbolChart(symbol, range)
      return { ...c, points: c.points ?? [] }
    },
    placeholderData: (prev) => prev,
    staleTime: range === '1D' ? 60_000 : 5 * 60_000,
    refetchInterval: range === '1D' ? 3 * 60_000 : false,
  })

export const useSparklines = (symbols: string[]) =>
  useQuery({
    queryKey: ['sparklines', [...symbols].sort().join(',')],
    queryFn: async () => (await HistoryService.Sparklines(symbols)) ?? {},
    enabled: symbols.length > 0,
    staleTime: 3 * 60_000,
    refetchInterval: 3 * 60_000,
    placeholderData: (prev) => prev,
  })
