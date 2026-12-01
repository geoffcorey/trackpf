import { create } from 'zustand'
import { persist } from 'zustand/middleware'

export type SortDir = 'asc' | 'desc'
export type SortState<K extends string = string> = { key: K; dir: SortDir } | null

/** Which tables' sort is remembered; each table kind shares one sort across all its pages. */
export type SortTable = 'watchlist' | 'portfolio'

type SortStore = {
  sorts: Partial<Record<SortTable, SortState>>
  set: (table: SortTable, s: SortState) => void
}

const useSortStore = create<SortStore>()(
  persist(
    (set) => ({
      sorts: {},
      set: (table, s) => set((prev) => ({ sorts: { ...prev.sorts, [table]: s } })),
    }),
    { name: 'trackpf.sort' },
  ),
)

/**
 * Persisted column sort for a table. `toggle` cycles a column through
 * its first direction → the reverse → unsorted (the table's default order).
 * Text columns start ascending; numeric columns start descending (biggest first).
 */
export function useTableSort<K extends string>(table: SortTable, keys: readonly K[]) {
  const stored = useSortStore((s) => s.sorts[table])
  const setSort = useSortStore((s) => s.set)
  // Drop a stale persisted key (e.g. a column that no longer exists).
  const sort = stored && (keys as readonly string[]).includes(stored.key) ? (stored as SortState<K>) : null

  const toggle = (key: K, firstDir: SortDir) => {
    if (sort?.key !== key) setSort(table, { key, dir: firstDir })
    else if (sort.dir === firstDir) setSort(table, { key, dir: firstDir === 'asc' ? 'desc' : 'asc' })
    else setSort(table, null)
  }
  return { sort, toggle }
}

/**
 * Sorts rows by a value extracted per row. Missing values (null/undefined/NaN)
 * always sort last regardless of direction; ties keep their original order.
 */
export function sortRows<T>(rows: T[], sort: SortState, value: (row: T, key: string) => number | string | null | undefined): T[] {
  if (!sort) return rows
  const sign = sort.dir === 'asc' ? 1 : -1
  const keyed = rows.map((row, i) => ({ row, i, v: value(row, sort.key) }))
  const missing = (v: unknown) => v == null || (typeof v === 'number' && Number.isNaN(v))
  keyed.sort((a, b) => {
    const am = missing(a.v)
    const bm = missing(b.v)
    if (am || bm) return am === bm ? a.i - b.i : am ? 1 : -1
    const c =
      typeof a.v === 'string' && typeof b.v === 'string'
        ? a.v.localeCompare(b.v, undefined, { numeric: true, sensitivity: 'base' })
        : (a.v as number) - (b.v as number)
    return c * sign || a.i - b.i
  })
  return keyed.map((k) => k.row)
}
