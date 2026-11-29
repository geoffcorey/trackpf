import { Link } from 'react-router'
import { cn } from '@/lib/utils'

export function SymbolLink({ symbol, className }: { symbol: string; className?: string }) {
  return (
    <Link
      to={`/symbols/${encodeURIComponent(symbol)}`}
      onClick={(e) => e.stopPropagation()}
      className={cn('font-mono font-semibold underline-offset-4 hover:underline', className)}
    >
      {symbol}
    </Link>
  )
}
