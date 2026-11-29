import { useEffect } from 'react'
import { create } from 'zustand'
import { Events } from '@wailsio/runtime'
import { EngineStatus, Quotes, Valuations as ValuationsEvent } from '../../bindings/events'
import { QuoteService, type Position, type Quote, type Status, type Valuation, type Valuations } from '@bindings/engine'

/** Valuation with non-null arrays (generated types allow null for Go slices). */
export type LiveValuation = Omit<Valuation, 'positions' | 'pending'> & { positions: Position[]; pending: string[] }

/** Direction and time of a symbol's last price move, for flash animations. */
export type Tick = { dir: 1 | -1; at: number }

type LiveState = {
  loaded: boolean
  quotes: Record<string, Quote>
  ticks: Record<string, Tick>
  total: LiveValuation | null
  portfolios: Record<number, LiveValuation>
  status: Status | null
  applyQuotes: (qs: Quote[]) => void
  applyValuations: (v: Valuations) => void
  setStatus: (s: Status) => void
  load: () => Promise<void>
}

const normValuation = (v: Valuation): LiveValuation => ({ ...v, positions: v.positions ?? [], pending: v.pending ?? [] })

export const useLive = create<LiveState>((set, get) => ({
  loaded: false,
  quotes: {},
  ticks: {},
  total: null,
  portfolios: {},
  status: null,

  applyQuotes: (qs) => {
    const { quotes, ticks } = get()
    const nextQuotes = { ...quotes }
    const nextTicks = { ...ticks }
    const now = Date.now()
    for (const q of qs) {
      const prev = quotes[q.symbol]
      if (prev && prev.price !== q.price) nextTicks[q.symbol] = { dir: q.price > prev.price ? 1 : -1, at: now }
      nextQuotes[q.symbol] = q
    }
    set({ quotes: nextQuotes, ticks: nextTicks })
  },

  applyValuations: (v) => {
    const portfolios: Record<number, LiveValuation> = {}
    for (const p of v.portfolios ?? []) portfolios[p.portfolioId] = normValuation(p)
    set({ total: normValuation(v.total), portfolios })
  },

  setStatus: (status) => set({ status }),

  load: async () => {
    const snap = await QuoteService.Snapshot()
    const quotes: Record<string, Quote> = {}
    for (const q of snap.quotes ?? []) quotes[q.symbol] = q
    set({ quotes, status: snap.status, loaded: true })
    get().applyValuations(snap.valuations)
  },
}))

/** Loads the initial snapshot and subscribes to engine events. Mount once. */
export function useLiveSync() {
  useEffect(() => {
    const s = useLive.getState()
    const offs = [
      Events.On(Quotes, (ev) => s.applyQuotes(ev.data ?? [])),
      Events.On(ValuationsEvent, (ev) => s.applyValuations(ev.data)),
      Events.On(EngineStatus, (ev) => s.setStatus(ev.data)),
    ]
    void s.load()
    return () => offs.forEach((off) => off())
  }, [])
}

export const useQuote = (symbol: string) => useLive((s) => s.quotes[symbol])
export const useTick = (symbol: string) => useLive((s) => s.ticks[symbol])
export const usePortfolioValuation = (id: number) => useLive((s) => s.portfolios[id])
export const useTotalValuation = () => useLive((s) => s.total)
export const useEngineStatus = () => useLive((s) => s.status)
