import { Link } from 'react-router'
import { Briefcase, Eye } from 'lucide-react'
import { Card, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { PageHeader } from '@/components/page-header'
import { usePortfolios, useSettings, useWatchlists } from '@/lib/queries'

export function OverviewPage() {
  const portfolios = usePortfolios()
  const watchlists = useWatchlists()
  const settings = useSettings()

  return (
    <>
      <PageHeader title="Overview" subtitle={settings.data && `Valued in ${settings.data.baseCurrency}`} />
      <div className="grid gap-6 p-4">
        <section className="grid gap-3">
          <h2 className="text-sm font-medium text-muted-foreground">Portfolios</h2>
          <div className="grid grid-cols-[repeat(auto-fill,minmax(16rem,1fr))] gap-3">
            {portfolios.data?.map((p) => (
              <Link key={p.id} to={`/portfolios/${p.id}`}>
                <Card className="transition-colors hover:bg-muted/40">
                  <CardHeader>
                    <CardTitle className="flex items-center gap-2">
                      <Briefcase className="size-4 text-emerald-500" /> {p.name}
                    </CardTitle>
                    <CardDescription>
                      {p.lotCount} lot{p.lotCount === 1 ? '' : 's'}
                    </CardDescription>
                  </CardHeader>
                </Card>
              </Link>
            ))}
            {portfolios.data?.length === 0 && (
              <p className="text-sm text-muted-foreground">No portfolios yet. Use + next to “Portfolios” in the sidebar.</p>
            )}
          </div>
        </section>
        <section className="grid gap-3">
          <h2 className="text-sm font-medium text-muted-foreground">Watchlists</h2>
          <div className="grid grid-cols-[repeat(auto-fill,minmax(16rem,1fr))] gap-3">
            {watchlists.data?.map((w) => (
              <Link key={w.id} to={`/watchlists/${w.id}`}>
                <Card className="transition-colors hover:bg-muted/40">
                  <CardHeader>
                    <CardTitle className="flex items-center gap-2">
                      <Eye className="size-4 text-sky-500" /> {w.name}
                    </CardTitle>
                    <CardDescription className="truncate font-mono">
                      {w.items.length ? w.items.map((i) => i.symbol).join(' · ') : 'Empty'}
                    </CardDescription>
                  </CardHeader>
                </Card>
              </Link>
            ))}
            {watchlists.data?.length === 0 && (
              <p className="text-sm text-muted-foreground">No watchlists yet. Use + next to “Watchlists” in the sidebar.</p>
            )}
          </div>
        </section>
      </div>
    </>
  )
}
