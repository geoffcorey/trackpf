import { useState, type ReactNode } from 'react'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { errorMessage } from '@/lib/errors'

/** Prompts for a name (create / rename). onSubmit rejects to show an error. */
export function NameDialog({
  open,
  onOpenChange,
  title,
  description,
  label = 'Name',
  initial = '',
  submitLabel = 'Save',
  onSubmit,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  title: string
  description?: ReactNode
  label?: string
  initial?: string
  submitLabel?: string
  onSubmit: (name: string) => Promise<unknown>
}) {
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-sm">
        {/* Remount the form each time the dialog opens so state resets. */}
        {open && (
          <NameForm
            title={title}
            description={description}
            label={label}
            initial={initial}
            submitLabel={submitLabel}
            onSubmit={onSubmit}
            onDone={() => onOpenChange(false)}
          />
        )}
      </DialogContent>
    </Dialog>
  )
}

function NameForm(props: {
  title: string
  description?: ReactNode
  label: string
  initial: string
  submitLabel: string
  onSubmit: (name: string) => Promise<unknown>
  onDone: () => void
}) {
  const [name, setName] = useState(props.initial)
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  async function submit(e: React.FormEvent) {
    e.preventDefault()
    setBusy(true)
    setError('')
    try {
      await props.onSubmit(name)
      props.onDone()
    } catch (err) {
      setError(errorMessage(err))
    } finally {
      setBusy(false)
    }
  }

  return (
    <form onSubmit={submit} className="grid gap-4">
      <DialogHeader>
        <DialogTitle>{props.title}</DialogTitle>
        {props.description && <DialogDescription>{props.description}</DialogDescription>}
      </DialogHeader>
      <div className="grid gap-2">
        <Label htmlFor="name-input">{props.label}</Label>
        <Input id="name-input" value={name} onChange={(e) => setName(e.target.value)} autoFocus maxLength={64} />
        {error && <p className="text-sm text-destructive">{error}</p>}
      </div>
      <DialogFooter>
        <Button type="submit" disabled={busy || !name.trim()}>
          {props.submitLabel}
        </Button>
      </DialogFooter>
    </form>
  )
}
