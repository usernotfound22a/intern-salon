import { useEffect, useState } from "react"
import { createFileRoute } from "@tanstack/react-router"
import { getPublishedProfile  } from "@/lib/profile-api"
import type {SalonProfile} from "@/lib/profile-api";

export const Route = createFileRoute("/salon")({
  component: PublicSalon,
})

function formatHours(d: { open: string; close: string; closed: boolean }) {
  return d.closed ? "Closed" : `${d.open}–${d.close}`
}

function PublicSalon() {
  const [profile, setProfile] = useState<SalonProfile | null>(null)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState(false)

  async function load() {
    setLoading(true)
    setError(false)
    try {
      setProfile(await getPublishedProfile())
    } catch {
      setError(true)
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    load()
  }, [])

  let body: React.ReactNode

  if (loading) {
    body = (
      <div className="mx-auto max-w-3xl space-y-4 p-6">
        <div className="h-56 animate-pulse rounded-lg bg-secondary/60" />
        <div className="h-8 w-1/2 animate-pulse rounded-lg bg-secondary/60" />
        <div className="h-24 animate-pulse rounded-lg bg-secondary/60" />
      </div>
    )
  } else if (error) {
    body = (
      <div className="mx-auto max-w-3xl p-6">
        <div className="rounded-lg border-t-4 border-t-primary bg-white p-6">
          <h1 className="text-xl text-primary">We couldn't load this salon</h1>
          <p className="mt-2 text-sm text-muted-foreground">
            Something went wrong. Please try again.
          </p>
          <button
            onClick={load}
            className="mt-4 rounded-lg bg-primary px-4 py-2 text-sm font-medium text-primary-foreground hover:bg-primary/90"
          >
            Try again
          </button>
        </div>
      </div>
    )
  } else if (!profile) {
    body = (
      <div className="mx-auto max-w-3xl p-6">
        <div className="rounded-lg border-t-4 border-t-gold bg-white p-6">
          <h1 className="text-xl text-primary">This salon isn't published yet</h1>
          <p className="mt-2 text-sm text-muted-foreground">
            Check back soon.
          </p>
        </div>
      </div>
    )
  } else {
    const rows = [
      { label: "Mon–Fri", d: profile.hours.weekdays },
      { label: "Saturday", d: profile.hours.saturday },
      { label: "Sunday", d: profile.hours.sunday },
    ]
    body = (
      <div className="mx-auto max-w-3xl p-4 sm:p-6">
        <div className="overflow-hidden rounded-lg border-2 border-gold bg-white">
          {profile.coverPhoto ? (
            <img
              src={profile.coverPhoto}
              alt={`${profile.name} cover`}
              className="h-56 w-full object-cover sm:h-72"
            />
          ) : (
            <div className="flex h-56 items-center justify-center bg-primary text-6xl text-gold sm:h-72">
              {profile.name.trim().charAt(0).toUpperCase() || "S"}
            </div>
          )}

          <div className="space-y-6 p-6">
            <div>
              <h1 className="text-3xl text-primary">{profile.name}</h1>
              <p className="mt-1 text-sm text-muted-foreground">
                {profile.address}
              </p>
            </div>

            <div className="h-1 w-16 rounded bg-gold" />

            <p className="text-sm leading-relaxed">{profile.about}</p>

            <div className="grid gap-6 sm:grid-cols-2">
              <div>
                <h2 className="mb-2 text-lg text-primary">Opening hours</h2>
                {rows.map((r) => (
                  <div
                    key={r.label}
                    className="flex border-b border-gold/40 py-2 text-sm last:border-b-0"
                  >
                    <span className="w-24 font-medium">{r.label}</span>
                    <span className="text-foreground/80">
                      {formatHours(r.d)}
                    </span>
                  </div>
                ))}
              </div>

              <div>
                <h2 className="mb-2 text-lg text-primary">Contact</h2>
                <p className="text-sm">
                  <a
                    className="text-primary underline"
                    href={`mailto:${profile.email}`}
                  >
                    {profile.email}
                  </a>
                </p>
                <p className="mt-1 text-sm">
                  <a
                    className="text-primary underline"
                    href={`tel:${profile.phone.replace(/\s/g, "")}`}
                  >
                    {profile.phone}
                  </a>
                </p>
              </div>
            </div>
          </div>
        </div>
      </div>
    )
  }

  return (
    <div className="min-h-screen bg-background">
      <header className="flex h-16 items-center border-b-4 border-gold bg-primary px-6">
        <span className="font-semibold tracking-wide text-white">
          SALON / <span className="text-gold">BOOK</span>
        </span>
      </header>
      {body}
    </div>
  )
}