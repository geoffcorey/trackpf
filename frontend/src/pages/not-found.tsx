import { Link } from 'react-router'
import { Button } from '@/components/ui/button'
import { PageHeader } from '@/components/page-header'

export function NotFound({ what }: { what: string }) {
  return (
    <>
      <PageHeader title="Not found" />
      <div className="flex flex-col items-center gap-3 py-24 text-center">
        <p className="text-muted-foreground">This {what} doesn't exist. It may have been deleted.</p>
        <Button asChild variant="outline">
          <Link to="/">Back to overview</Link>
        </Button>
      </div>
    </>
  )
}
