import { useState } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import { toast } from 'sonner'
import { AlertTriangle, Briefcase, CheckCircle2, Eye, FileUp, Loader2, XCircle } from 'lucide-react'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { errorMessage } from '@/lib/errors'
import { usePortfolios } from '@/lib/queries'
import { useUi } from '@/lib/ui'
import { cn } from '@/lib/utils'
import { ImportService, type ImportPlan } from '@bindings/services'

type Kind = 'ticker' | 'csv'

export function ImportDialog() {
  const open = useUi((s) => s.importOpen)
  const setOpen = useUi((s) => s.setImportOpen)
  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogContent className="sm:max-w-2xl">{open && <ImportFlow onDone={() => setOpen(false)} />}</DialogContent>
    </Dialog>
  )
}

function ImportFlow({ onDone }: { onDone: () => void }) {
  const qc = useQueryClient()
  const portfolios = usePortfolios()
  const [kind, setKind] = useState<Kind>('ticker')
  const [file, setFile] = useState<File | null>(null)
  const [portfolioName, setPortfolioName] = useState('Imported')
  const [plan, setPlan] = useState<ImportPlan | null>(null)
  const [applySettings, setApplySettings] = useState(false)
  const [busy, setBusy] = useState<'preview' | 'apply' | null>(null)
  const [error, setError] = useState('')

  async function preview() {
    if (!file) return
    setBusy('preview')
    setError('')
    try {
      const text = await file.text()
      const p = kind === 'ticker' ? await ImportService.PreviewTickerYAML(text) : await ImportService.PreviewCSV(text, portfolioName)
      setPlan(p)
    } catch (err) {
      setError(errorMessage(err))
    } finally {
      setBusy(null)
    }
  }

  async function apply() {
    if (!plan) return
    setBusy('apply')
    setError('')
    try {
      const r = await ImportService.Apply(plan, applySettings)
      await qc.invalidateQueries()
      const parts = [
        r.lotsAdded && `${r.lotsAdded} lot${r.lotsAdded === 1 ? '' : 's'}`,
        r.symbolsAdded && `${r.symbolsAdded} watchlist symbol${r.symbolsAdded === 1 ? '' : 's'}`,
      ].filter(Boolean)
      toast.success(`Imported ${parts.join(' and ') || 'nothing new'}`, {
        description: [r.portfoliosCreated && `${r.portfoliosCreated} new portfolio(s)`, r.watchlistsCreated && `${r.watchlistsCreated} new watchlist(s)`]
          .filter(Boolean)
          .join(', '),
      })
      onDone()
    } catch (err) {
      setError(errorMessage(err))
    } finally {
      setBusy(null)
    }
  }

  if (plan) {
    const failed = (plan.symbols ?? []).filter((s) => s.error)
    const lots = (plan.portfolios ?? []).reduce((n, p) => n + (p.lots?.length ?? 0), 0)
    const syms = (plan.watchlists ?? []).reduce((n, w) => n + (w.symbols?.length ?? 0), 0)
    return (
      <div className="grid gap-4">
        <DialogHeader>
          <DialogTitle>Review import</DialogTitle>
          <DialogDescription>
            {lots} lot{lots === 1 ? '' : 's'} and {syms} watchlist symbol{syms === 1 ? '' : 's'} will be added. Lots are added, not merged, so importing
            the same file twice duplicates them.
          </DialogDescription>
        </DialogHeader>
        <div className="grid max-h-[50vh] gap-4 overflow-auto pr-1">
          {(plan.portfolios ?? []).map((p) => (
            <PlanRow key={`p-${p.name}`} icon={<Briefcase className="size-4 text-emerald-500" />} name={p.name} exists={p.exists}>
              {p.lots?.length ?? 0} lot{p.lots?.length === 1 ? '' : 's'}: {[...new Set((p.lots ?? []).map((l) => l.symbol))].join(', ')}
            </PlanRow>
          ))}
          {(plan.watchlists ?? []).map((w) => (
            <PlanRow key={`w-${w.name}`} icon={<Eye className="size-4 text-sky-500" />} name={w.name} exists={w.exists}>
              {(w.symbols ?? []).join(', ') || 'no valid symbols'}
            </PlanRow>
          ))}
          {failed.length > 0 && (
            <div className="rounded-lg border border-destructive/40 p-3 text-sm">
              <div className="mb-1 flex items-center gap-2 font-medium">
                <XCircle className="size-4 text-destructive" /> {failed.length} symbol{failed.length === 1 ? '' : 's'} couldn't be found and will be skipped
              </div>
              <ul className="ml-6 list-disc text-muted-foreground">
                {failed.map((s) => (
                  <li key={s.input}>
                    <span className="font-mono">{s.input}</span>: {s.error}
                  </li>
                ))}
              </ul>
            </div>
          )}
          {(plan.warnings ?? []).length > 0 && (
            <div className="rounded-lg border border-amber-500/40 p-3 text-sm">
              <div className="mb-1 flex items-center gap-2 font-medium">
                <AlertTriangle className="size-4 text-amber-500" /> Warnings
              </div>
              <ul className="ml-6 list-disc text-muted-foreground">
                {plan.warnings!.map((w) => (
                  <li key={w}>{w}</li>
                ))}
              </ul>
            </div>
          )}
          {plan.settings && (plan.settings.baseCurrency || plan.settings.refreshIntervalSeconds > 0) && (
            <label className="flex items-start gap-2 text-sm">
              <input type="checkbox" className="mt-1" checked={applySettings} onChange={(e) => setApplySettings(e.target.checked)} />
              <span>
                Also use this config's settings:{' '}
                {[
                  plan.settings.baseCurrency && `base currency ${plan.settings.baseCurrency}`,
                  plan.settings.refreshIntervalSeconds > 0 && `refresh every ${plan.settings.refreshIntervalSeconds}s`,
                ]
                  .filter(Boolean)
                  .join(', ')}
              </span>
            </label>
          )}
        </div>
        {error && <p className="text-sm text-destructive">{error}</p>}
        <DialogFooter>
          <Button variant="outline" onClick={() => setPlan(null)} disabled={busy !== null}>
            Back
          </Button>
          <Button onClick={apply} disabled={busy !== null || (lots === 0 && syms === 0)}>
            {busy === 'apply' ? <Loader2 className="animate-spin" /> : <CheckCircle2 />} Import
          </Button>
        </DialogFooter>
      </div>
    )
  }

  return (
    <div className="grid gap-4">
      <DialogHeader>
        <DialogTitle>Import</DialogTitle>
        <DialogDescription>Bring in a ticker config or a spreadsheet of lots. You'll review everything before it's saved.</DialogDescription>
      </DialogHeader>
      <div className="grid grid-cols-2 gap-2">
        {(
          [
            ['ticker', 'ticker config', '~/.ticker.yaml: watchlists, lots, groups'],
            ['csv', 'CSV of lots', 'symbol, quantity, price, fees, date, notes'],
          ] as const
        ).map(([k, title, desc]) => (
          <button
            key={k}
            onClick={() => {
              setKind(k)
              setFile(null)
              setError('')
            }}
            className={cn('rounded-lg border p-3 text-left transition-colors hover:bg-muted/50', kind === k && 'border-primary bg-muted/40')}
          >
            <div className="text-sm font-medium">{title}</div>
            <div className="text-xs text-muted-foreground">{desc}</div>
          </button>
        ))}
      </div>
      <div className="grid gap-2">
        <Label htmlFor="import-file">File</Label>
        <Input
          id="import-file"
          type="file"
          accept={kind === 'ticker' ? '.yaml,.yml,text/yaml' : '.csv,text/csv'}
          onChange={(e) => setFile(e.target.files?.[0] ?? null)}
        />
      </div>
      {kind === 'csv' && (
        <div className="grid gap-2">
          <Label htmlFor="import-portfolio">Into portfolio</Label>
          <Input id="import-portfolio" list="import-portfolios" value={portfolioName} onChange={(e) => setPortfolioName(e.target.value)} />
          <datalist id="import-portfolios">
            {portfolios.data?.map((p) => (
              <option key={p.id} value={p.name} />
            ))}
          </datalist>
          <p className="text-xs text-muted-foreground">
            An existing portfolio gets the lots added; a new name creates one. Header names are matched (e.g. Symbol, Shares, Price); without a
            header, columns are read in the order above. Dates: YYYY-MM-DD or M/D/YYYY.
          </p>
        </div>
      )}
      {error && <p className="text-sm text-destructive">{error}</p>}
      <DialogFooter>
        <Button onClick={preview} disabled={!file || busy !== null || (kind === 'csv' && !portfolioName.trim())}>
          {busy === 'preview' ? <Loader2 className="animate-spin" /> : <FileUp />}
          {busy === 'preview' ? 'Checking symbols…' : 'Preview'}
        </Button>
      </DialogFooter>
    </div>
  )
}

function PlanRow({ icon, name, exists, children }: { icon: React.ReactNode; name: string; exists: boolean; children: React.ReactNode }) {
  return (
    <div className="rounded-lg border p-3 text-sm">
      <div className="flex items-center gap-2 font-medium">
        {icon} {name}
        <Badge variant={exists ? 'secondary' : 'default'}>{exists ? 'add to existing' : 'new'}</Badge>
      </div>
      <div className="mt-1 text-muted-foreground">{children}</div>
    </div>
  )
}
