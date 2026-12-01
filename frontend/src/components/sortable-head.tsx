import { ArrowDown, ArrowUp, ArrowUpDown } from 'lucide-react'
import { TableHead } from '@/components/ui/table'
import type { SortDir, SortState } from '@/lib/sort'
import { cn } from '@/lib/utils'

/** A table header cell that toggles the table's sort when clicked. */
export function SortableHead<K extends string>({
  sortKey,
  sort,
  onSort,
  firstDir = 'desc',
  align = 'left',
  className,
  children,
}: {
  sortKey: K
  sort: SortState<K>
  onSort: (key: K, firstDir: SortDir) => void
  firstDir?: SortDir
  align?: 'left' | 'right'
  className?: string
  children: React.ReactNode
}) {
  const active = sort?.key === sortKey ? sort.dir : null
  const Icon = active === 'asc' ? ArrowUp : active === 'desc' ? ArrowDown : ArrowUpDown
  return (
    <TableHead
      className={cn(align === 'right' && 'text-right', className)}
      aria-sort={active === 'asc' ? 'ascending' : active === 'desc' ? 'descending' : 'none'}
    >
      <button
        type="button"
        onClick={() => onSort(sortKey, firstDir)}
        className={cn(
          'group inline-flex cursor-pointer items-center gap-1 rounded-sm font-medium outline-none select-none focus-visible:ring-2 focus-visible:ring-ring',
          align === 'right' && 'flex-row-reverse',
        )}
      >
        {children}
        <Icon
          className={cn('size-3.5 shrink-0', active ? 'opacity-100' : 'opacity-0 group-hover:opacity-60 group-focus-visible:opacity-60')}
          aria-hidden
        />
      </button>
    </TableHead>
  )
}
