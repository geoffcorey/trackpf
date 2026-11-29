import { useQuery } from '@tanstack/react-query'
import { Activity, Database } from 'lucide-react'
import { Badge } from '@/components/ui/badge'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { AppService } from '@bindings/services'

export default function App() {
  const info = useQuery({ queryKey: ['app-info'], queryFn: () => AppService.Info() })

  return (
    <main className="flex min-h-svh items-center justify-center bg-background p-6 text-foreground">
      <Card className="w-full max-w-md">
        <CardHeader>
          <CardTitle className="flex items-center gap-2">
            <Activity className="size-5 text-emerald-500" /> trackpf
          </CardTitle>
          <CardDescription>Portfolio tracker</CardDescription>
        </CardHeader>
        <CardContent className="space-y-3 text-sm">
          {info.isPending && <Badge variant="secondary">loading…</Badge>}
          {info.isError && <Badge variant="destructive">{String(info.error)}</Badge>}
          {info.data && (
            <>
              <Row label="Version" value={info.data.version} />
              <Row label="Schema" value={`v${info.data.schemaVersion}`} />
              <div className="flex items-start gap-2 text-muted-foreground">
                <Database className="mt-0.5 size-4 shrink-0" />
                <code className="break-all text-xs">{info.data.databasePath}</code>
              </div>
            </>
          )}
        </CardContent>
      </Card>
    </main>
  )
}

function Row({ label, value }: { label: string; value: string }) {
  return (
    <div className="flex items-center justify-between">
      <span className="text-muted-foreground">{label}</span>
      <span className="font-medium tabular-nums">{value}</span>
    </div>
  )
}
