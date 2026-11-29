import { useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { toast } from 'sonner'
import { Database, ExternalLink, FileUp, Scale } from 'lucide-react'
import { Browser } from '@wailsio/runtime'
import { Dialog, DialogContent, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardFooter, CardHeader, CardTitle } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { PageHeader } from '@/components/page-header'
import { errorMessage } from '@/lib/errors'
import { useCurrencies, useSettings, useUpdateSettings } from '@/lib/queries'
import { useUi } from '@/lib/ui'
import { AppService, type Settings } from '@bindings/services'

export function SettingsPage() {
  const settings = useSettings()
  if (!settings.data) return <PageHeader title="Settings" />
  // Remount the form when saved settings change so it starts from them.
  return <SettingsForm key={JSON.stringify(settings.data)} saved={settings.data} />
}

function SettingsForm({ saved }: { saved: Settings }) {
  const currencies = useCurrencies()
  const update = useUpdateSettings()
  const info = useQuery({ queryKey: ['app-info'], queryFn: () => AppService.Info() })
  const [form, setForm] = useState<Settings>(saved)
  const [error, setError] = useState('')
  const setImportOpen = useUi((s) => s.setImportOpen)
  const [legal, setLegal] = useState<'license' | 'notices' | null>(null)
  const legalText = useQuery({
    queryKey: ['legal', legal],
    queryFn: () => (legal === 'license' ? AppService.License() : AppService.Notices()),
    enabled: legal !== null,
    staleTime: Infinity,
  })

  const currencyOptions = [...new Set([...(currencies.data ?? []), form.baseCurrency])]
  const dirty = JSON.stringify(form) !== JSON.stringify(saved)

  async function save(e: React.FormEvent) {
    e.preventDefault()
    setError('')
    try {
      await update.mutateAsync(form)
      toast.success('Settings saved')
    } catch (err) {
      setError(errorMessage(err))
    }
  }

  return (
    <>
      <PageHeader title="Settings" />
      <div className="grid max-w-2xl gap-6 p-4">
        <Card>
          <form onSubmit={save}>
            <CardHeader>
              <CardTitle>Preferences</CardTitle>
              <CardDescription>All portfolios are valued in your base currency.</CardDescription>
            </CardHeader>
            <CardContent className="grid gap-5 py-6">
              <div className="grid grid-cols-[10rem_1fr] items-center gap-4">
                <Label>Base currency</Label>
                <Select value={form.baseCurrency} onValueChange={(v) => setForm({ ...form, baseCurrency: v })}>
                  <SelectTrigger className="w-40">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    {currencyOptions.map((c) => (
                      <SelectItem key={c} value={c} className="font-mono">
                        {c}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              </div>
              <div className="grid grid-cols-[10rem_1fr] items-center gap-4">
                <Label htmlFor="refresh">Refresh every</Label>
                <div className="flex items-center gap-2">
                  <Input
                    id="refresh"
                    type="number"
                    min={2}
                    max={300}
                    className="w-24"
                    value={form.refreshIntervalSeconds}
                    onChange={(e) => setForm({ ...form, refreshIntervalSeconds: Number(e.target.value) })}
                  />
                  <span className="text-sm text-muted-foreground">seconds</span>
                </div>
              </div>
              <div className="grid grid-cols-[10rem_1fr] items-center gap-4">
                <Label>Theme</Label>
                <Select value={form.theme} onValueChange={(v) => setForm({ ...form, theme: v })}>
                  <SelectTrigger className="w-40">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="dark">Dark</SelectItem>
                    <SelectItem value="light">Light</SelectItem>
                    <SelectItem value="system">System</SelectItem>
                  </SelectContent>
                </Select>
              </div>
              {error && <p className="text-sm text-destructive">{error}</p>}
            </CardContent>
            <CardFooter className="justify-end gap-2 pt-6">
              <Button type="button" variant="ghost" disabled={!dirty} onClick={() => setForm(saved)}>
                Reset
              </Button>
              <Button type="submit" disabled={!dirty || update.isPending}>
                Save
              </Button>
            </CardFooter>
          </form>
        </Card>

        <Card>
          <CardHeader>
            <CardTitle>Import</CardTitle>
            <CardDescription>Bring in your ticker config (watchlists, lots, groups) or a CSV of lots.</CardDescription>
          </CardHeader>
          <CardFooter className="pt-6">
            <Button variant="outline" onClick={() => setImportOpen(true)}>
              <FileUp /> Import…
            </Button>
          </CardFooter>
        </Card>

        <Card>
          <CardHeader>
            <CardTitle>About</CardTitle>
            <CardDescription>
              Live quotes from Yahoo Finance and Coinbase, powered by a port of the open-source{' '}
              <button className="underline underline-offset-2" onClick={() => Browser.OpenURL('https://github.com/achannarasappa/ticker')}>
                ticker
              </button>{' '}
              engine. Data may be delayed; not investment advice.
            </CardDescription>
          </CardHeader>
          {info.data && (
            <CardContent className="grid gap-2 pt-6 text-sm">
              <div className="flex justify-between">
                <span className="text-muted-foreground">Version</span>
                <span className="font-mono">{info.data.version}</span>
              </div>
              <div className="flex justify-between">
                <span className="text-muted-foreground">Schema</span>
                <span className="font-mono">v{info.data.schemaVersion}</span>
              </div>
              <div className="flex justify-between">
                <span className="text-muted-foreground">License</span>
                <span>GNU GPL v3.0</span>
              </div>
              {info.data.sourceUrl && (
                <div className="flex justify-between">
                  <span className="text-muted-foreground">Source code</span>
                  <button className="flex items-center gap-1 underline underline-offset-2" onClick={() => Browser.OpenURL(info.data!.sourceUrl)}>
                    {info.data.sourceUrl.replace(/^https?:\/\//, '')} <ExternalLink className="size-3" />
                  </button>
                </div>
              )}
              <div className="flex items-start gap-2 pt-1 text-muted-foreground">
                <Database className="mt-0.5 size-4 shrink-0" />
                <code className="text-xs break-all">{info.data.databasePath}</code>
              </div>
            </CardContent>
          )}
          <CardFooter className="gap-2 pt-6">
            <Button variant="outline" size="sm" onClick={() => setLegal('license')}>
              <Scale /> View license
            </Button>
            <Button variant="outline" size="sm" onClick={() => setLegal('notices')}>
              Notices
            </Button>
          </CardFooter>
        </Card>

        <Dialog open={legal !== null} onOpenChange={(o) => !o && setLegal(null)}>
          <DialogContent className="sm:max-w-2xl">
            <DialogHeader>
              <DialogTitle>{legal === 'license' ? 'GNU General Public License v3.0' : 'Notices'}</DialogTitle>
            </DialogHeader>
            <pre className="max-h-[60vh] overflow-auto rounded-md bg-muted/40 p-3 font-mono text-xs whitespace-pre-wrap">
              {legalText.data ?? 'Loading…'}
            </pre>
          </DialogContent>
        </Dialog>
      </div>
    </>
  )
}
