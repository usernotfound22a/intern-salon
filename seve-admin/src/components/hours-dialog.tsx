import { useEffect, useState } from "react"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { Switch } from "@/components/ui/switch"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import type { SalonProfile } from "@/lib/profile-api"

type Hours = SalonProfile["hours"]
type DayKey = keyof Hours

const rows: { key: DayKey; label: string }[] = [
  { key: "weekdays", label: "Mon–Fri" },
  { key: "saturday", label: "Saturday" },
  { key: "sunday", label: "Sunday" },
]

export function HoursDialog({
  open,
  onOpenChange,
  hours,
  onSave,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  hours: Hours
  onSave: (hours: Hours) => void
}) {
  const [draft, setDraft] = useState<Hours>(hours)
  const [errors, setErrors] = useState<Partial<Record<DayKey, string>>>({})

  // Start from the current hours every time the pop-up opens
  useEffect(() => {
    if (open) {
      setDraft(structuredClone(hours))
      setErrors({})
    }
  }, [open, hours])

  function setDay(key: DayKey, patch: Partial<Hours[DayKey]>) {
    setDraft((d) => ({ ...d, [key]: { ...d[key], ...patch } }))
    setErrors((e) => ({ ...e, [key]: undefined }))
  }

  function handleSave() {
    const errs: Partial<Record<DayKey, string>> = {}
    for (const { key } of rows) {
      const d = draft[key]
      if (!d.closed && (!d.open || !d.close)) {
        errs[key] = "Choose an opening and closing time."
      } else if (!d.closed && d.close <= d.open) {
        errs[key] = "Closing time must be after opening time."
      }
    }
    setErrors(errs)
    if (Object.keys(errs).length > 0) return
    onSave(draft)
    onOpenChange(false)
  }

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="bg-white sm:max-w-md">
        <DialogHeader>
          <DialogTitle className="text-primary">Edit opening hours</DialogTitle>
          <DialogDescription>
            These times are shown on your booking page.
          </DialogDescription>
        </DialogHeader>

        <div className="space-y-4">
          {rows.map(({ key, label }) => {
            const d = draft[key]
            return (
              <div key={key} className="space-y-2">
                <div className="flex items-center justify-between">
                  <span className="text-sm font-medium">{label}</span>
                  <label className="flex items-center gap-2 text-xs text-muted-foreground">
                    Closed
                    <Switch
                      checked={d.closed}
                      onCheckedChange={(checked) =>
                        setDay(key, { closed: checked })
                      }
                    />
                  </label>
                </div>

                {!d.closed && (
                  <div className="flex items-center gap-2">
                    <Input
                      type="time"
                      className="bg-white"
                      value={d.open}
                      onChange={(e) => setDay(key, { open: e.target.value })}
                    />
                    <span className="text-sm text-muted-foreground">to</span>
                    <Input
                      type="time"
                      className="bg-white"
                      value={d.close}
                      onChange={(e) => setDay(key, { close: e.target.value })}
                    />
                  </div>
                )}

                {errors[key] && (
                  <p className="text-xs text-destructive">{errors[key]}</p>
                )}
              </div>
            )
          })}
        </div>

        <DialogFooter>
          <Button
            type="button"
            variant="outline"
            className="border-primary bg-transparent text-primary hover:bg-primary/10"
            onClick={() => onOpenChange(false)}
          >
            Cancel
          </Button>
          <Button type="button" onClick={handleSave}>
            Apply hours
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}