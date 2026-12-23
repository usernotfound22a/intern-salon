import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import type { SalonProfile } from "@/lib/profile-api"

function formatHours(d: { open: string; close: string; closed: boolean }) {
  return d.closed ? "Closed" : `${d.open}–${d.close}`
}

export function SalonPreviewDialog({
  open,
  onOpenChange,
  profile,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  profile: SalonProfile
}) {
  const rows = [
    { label: "Mon–Fri", d: profile.hours.weekdays },
    { label: "Saturday", d: profile.hours.saturday },
    { label: "Sunday", d: profile.hours.sunday },
  ]

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="max-h-[90vh] overflow-y-auto bg-background sm:max-w-lg">
        <DialogHeader>
          <DialogTitle className="text-primary">Salon preview</DialogTitle>
          <DialogDescription>
            This is how customers will see your salon.
          </DialogDescription>
        </DialogHeader>

        <div className="overflow-hidden rounded-lg border-2 border-gold bg-white">
          {/* Cover */}
          {profile.coverPhoto ? (
            <img
              src={profile.coverPhoto}
              alt={`${profile.name} cover`}
              className="h-40 w-full object-cover"
            />
          ) : (
            <div className="flex h-40 items-center justify-center bg-primary text-4xl text-gold">
              {profile.name.trim().charAt(0).toUpperCase() || "S"}
            </div>
          )}

          <div className="space-y-5 p-5">
            <div>
              <h2 className="text-2xl text-primary">
                {profile.name || "Your salon name"}
              </h2>
              <p className="mt-1 text-sm text-muted-foreground">
                {profile.address || "Your address"}
              </p>
            </div>

            <div className="h-1 w-12 rounded bg-gold" />

            <p className="text-sm text-foreground/90">
              {profile.about || "Tell customers about your salon."}
            </p>

            <div>
              <h3 className="mb-2 text-sm font-semibold text-primary">
                Opening hours
              </h3>
              {rows.map((r) => (
                <div
                  key={r.label}
                  className="flex border-b border-gold/40 py-2 text-sm last:border-b-0"
                >
                  <span className="w-24 font-medium">{r.label}</span>
                  <span className="text-foreground/80">{formatHours(r.d)}</span>
                </div>
              ))}
            </div>

            <div className="space-y-1 text-sm">
              <h3 className="mb-2 text-sm font-semibold text-primary">Contact</h3>
              <p>{profile.email || "Email not set"}</p>
              <p>{profile.phone || "Phone not set"}</p>
            </div>
          </div>
        </div>
      </DialogContent>
    </Dialog>
  )
}