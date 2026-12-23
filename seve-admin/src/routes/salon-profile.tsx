import { useEffect, useRef, useState } from "react"
import { createFileRoute, Link } from "@tanstack/react-router"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { Textarea } from "@/components/ui/textarea"
import { Label } from "@/components/ui/label"
import { Card, CardContent } from "@/components/ui/card"
import {
  getProfile,
  saveProfile,
  publishProfile
  
} from "@/lib/profile-api"
import type {SalonProfile as Profile} from "@/lib/profile-api";
import { HoursDialog } from "@/components/hours-dialog"
import { SalonPreviewDialog } from "@/components/salon-preview-dialog"

export const Route = createFileRoute("/salon-profile")({
  component: SalonProfile,
})

const nav = ["Calendar", "Salon profile", "Services", "Staff"]
const settings = ["Booking settings", "Account & billing"]

const outlineBtn =
  "w-full border-primary bg-transparent text-primary hover:bg-primary/10"

const MAX_PHOTO_MB = 5

type FieldKey = "name" | "address" | "email" | "phone" | "about"
type Errors = Partial<Record<FieldKey, string>>

function validate(f: Profile): Errors {
  const e: Errors = {}
  if (!f.name.trim()) e.name = "Salon name is required."
  if (!f.address.trim()) e.address = "Address is required."
  if (!f.email.trim()) e.email = "Email is required."
  else if (!/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(f.email))
    e.email = "Enter a valid email address."
  const digits = f.phone.replace(/\D/g, "")
  if (!f.phone.trim()) e.phone = "Phone number is required."
  else if (!/^[+\d\s()-]+$/.test(f.phone) || digits.length < 7 || digits.length > 15)
    e.phone = "Enter a valid phone number."
  if (f.about.length > 500) e.about = "Keep it under 500 characters."
  return e
}

function NavItem({
  children,
  active,
  to,
  onClick,
}: {
  children: React.ReactNode
  active?: boolean
  to?: string
  onClick?: () => void
}) {
  const className = `w-full text-left rounded-lg px-3 py-2 text-sm transition-colors border-l-4 ${
    active
      ? "bg-secondary text-primary font-semibold border-gold"
      : "text-white/85 hover:bg-white/10 border-transparent"
  }`
  if (to) {
    return (
      <Link to={to} className={className}>
        {children}
      </Link>
    )
  }
  return <button type="button" onClick={onClick} className={className}>{children}</button>
}

function FieldError({ text }: { text?: string }) {
  if (!text) return null
  return <p className="text-xs text-destructive">{text}</p>
}

function Skeleton({ className }: { className: string }) {
  return <div className={`animate-pulse rounded-lg bg-secondary/60 ${className}`} />
}

function formatHours(d: { open: string; close: string; closed: boolean }) {
  return d.closed ? "Closed" : `${d.open}–${d.close}`
}

function SalonProfile() {
  const [saved, setSaved] = useState<Profile | null>(null)
  const [form, setForm] = useState<Profile | null>(null)
  const [loading, setLoading] = useState(true)
  const [loadError, setLoadError] = useState(false)
  const [saving, setSaving] = useState(false)
  const [publishing, setPublishing] = useState(false)
  const [errors, setErrors] = useState<Errors>({})
  const [photoError, setPhotoError] = useState("")
  const fileRef = useRef<HTMLInputElement>(null)
  const [hoursOpen, setHoursOpen] = useState(false)
  const [previewOpen, setPreviewOpen] = useState(false)
  const [notice, setNotice] = useState<{
    type: "success" | "error"
    text: string
  } | null>(null)

  async function load() {
    setLoading(true)
    setLoadError(false)
    try {
      const p = await getProfile()
      setSaved(p)
      setForm(p)
    } catch {
      setLoadError(true)
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    load()
  }, [])

  function update(field: FieldKey, value: string) {
    setForm((f) => (f ? { ...f, [field]: value } : f))
    setErrors((e) => ({ ...e, [field]: undefined }))
    setNotice(null)
  }

  function handlePhoto(e: React.ChangeEvent<HTMLInputElement>) {
    const file = e.target.files?.[0]
    e.target.value = ""
    if (!file) return
    if (!file.type.startsWith("image/")) {
      setPhotoError("Please choose an image file (PNG or JPG).")
      return
    }
    if (file.size > MAX_PHOTO_MB * 1024 * 1024) {
      setPhotoError(`Image is too large. Maximum size is ${MAX_PHOTO_MB} MB.`)
      return
    }
    setPhotoError("")
    const reader = new FileReader()
    reader.onload = () => {
      setForm((f) => (f ? { ...f, coverPhoto: reader.result as string } : f))
      setNotice(null)
    }
    reader.onerror = () => setPhotoError("Could not read that image. Try another.")
    reader.readAsDataURL(file)
  }

  function removePhoto() {
    setForm((f) => (f ? { ...f, coverPhoto: null } : f))
    setPhotoError("")
    setNotice(null)
  }

  const dirty =
    form !== null && saved !== null && JSON.stringify(form) !== JSON.stringify(saved)

  async function handleSave() {
    if (!form) return
    const errs = validate(form)
    setErrors(errs)
    if (Object.keys(errs).length > 0) {
      setNotice({ type: "error", text: "Please fix the highlighted fields." })
      return
    }
    setSaving(true)
    setNotice(null)
    try {
      const p = await saveProfile(form)
      setSaved(p)
      setForm(p)
      setNotice({
        type: "success",
        text: "Saved as a draft. Publish to make it visible to customers.",
      })
    } catch {
      setNotice({ type: "error", text: "Could not save. Please try again." })
    } finally {
      setSaving(false)
    }
  }

  async function handlePublish() {
    setPublishing(true)
    setNotice(null)
    try {
      const p = await publishProfile()
      setSaved(p)
      setForm(p)
      setNotice({ type: "success", text: "Profile published." })
    } catch {
      setNotice({ type: "error", text: "Could not publish. Please try again." })
    } finally {
      setPublishing(false)
    }
  }

  const isDraft = saved?.status === "draft"

  let content: React.ReactNode

  if (loading) {
    content = (
      <div className="mt-6 grid grid-cols-1 lg:grid-cols-[1fr_320px] gap-6">
        <div className="space-y-5">
          <Skeleton className="h-32" />
          <Skeleton className="h-10" />
          <Skeleton className="h-10" />
          <div className="grid grid-cols-2 gap-4">
            <Skeleton className="h-10" />
            <Skeleton className="h-10" />
          </div>
          <Skeleton className="h-24" />
        </div>
        <Skeleton className="h-96" />
      </div>
    )
  } else if (loadError || !form) {
    content = (
      <Card className="mt-6 border-t-4 border-t-primary">
        <CardContent className="p-6 space-y-4">
          <h2 className="text-lg text-primary">We couldn't load your profile</h2>
          <p className="text-sm text-muted-foreground">
            Something went wrong. Check your connection and try again.
          </p>
          <Button onClick={load}>Try again</Button>
        </CardContent>
      </Card>
    )
  } else {
    content = (
      <div className="mt-6 grid grid-cols-1 lg:grid-cols-[1fr_320px] gap-6 items-start">
        {/* Form */}
        <form className="space-y-5" onSubmit={(e) => e.preventDefault()}>
          {/* Cover photo */}
          <div className="space-y-2">
            <input
              ref={fileRef}
              type="file"
              accept="image/*"
              className="hidden"
              onChange={handlePhoto}
            />

            {form.coverPhoto ? (
              <div className="relative h-48 overflow-hidden rounded-lg border-2 border-gold">
                <img
                  src={form.coverPhoto}
                  alt="Salon cover preview"
                  className="h-full w-full object-cover"
                />
                <div className="absolute bottom-3 right-3 flex gap-2">
                  <Button
                    type="button"
                    variant="outline"
                    className="border-white bg-white/90 text-primary hover:bg-white"
                    onClick={() => fileRef.current?.click()}
                  >
                    Replace
                  </Button>
                  <Button type="button" onClick={removePhoto}>
                    Remove
                  </Button>
                </div>
              </div>
            ) : (
              <button
                type="button"
                onClick={() => fileRef.current?.click()}
                className="flex h-32 w-full flex-col items-center justify-center gap-1 rounded-lg border-2 border-dashed border-gold bg-secondary/40 text-sm text-primary transition-colors hover:bg-secondary/60"
              >
                <span className="font-medium">Cover photo / Upload image</span>
                <span className="text-xs text-muted-foreground">
                  PNG or JPG, up to {MAX_PHOTO_MB} MB
                </span>
              </button>
            )}

            <FieldError text={photoError} />
          </div>

          <div className="space-y-2">
            <Label htmlFor="name">Salon name</Label>
            <Input
              id="name"
              className="bg-white"
              value={form.name}
              aria-invalid={!!errors.name}
              onChange={(e) => update("name", e.target.value)}
            />
            <FieldError text={errors.name} />
          </div>

          <div className="space-y-2">
            <Label htmlFor="address">Address</Label>
            <Input
              id="address"
              className="bg-white"
              value={form.address}
              aria-invalid={!!errors.address}
              onChange={(e) => update("address", e.target.value)}
            />
            <FieldError text={errors.address} />
          </div>

          <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
            <div className="space-y-2">
              <Label htmlFor="email">Contact email</Label>
              <Input
                id="email"
                type="email"
                className="bg-white"
                value={form.email}
                aria-invalid={!!errors.email}
                onChange={(e) => update("email", e.target.value)}
              />
              <FieldError text={errors.email} />
            </div>
            <div className="space-y-2">
              <Label htmlFor="phone">Phone number</Label>
              <Input
                id="phone"
                type="tel"
                className="bg-white"
                value={form.phone}
                aria-invalid={!!errors.phone}
                onChange={(e) => update("phone", e.target.value)}
              />
              <FieldError text={errors.phone} />
            </div>
          </div>

          <div className="space-y-2">
            <Label htmlFor="about">About your salon</Label>
            <Textarea
              id="about"
              rows={4}
              className="bg-white"
              value={form.about}
              aria-invalid={!!errors.about}
              onChange={(e) => update("about", e.target.value)}
            />
            <div className="flex justify-between">
              <FieldError text={errors.about} />
              <span className="ml-auto text-xs text-muted-foreground">
                {form.about.length}/500
              </span>
            </div>
          </div>
        </form>

        {/* Right column */}
        <div className="space-y-6">
          <Card className="bg-card border-t-4 border-t-gold">
            <CardContent className="p-6">
              <h2 className="text-lg text-primary">Opening hours</h2>
              <p className="text-xs text-muted-foreground mt-1">
                Shown on your booking page
              </p>

              <div className="mt-4">
                {[
                  { label: "Mon–Fri", d: form.hours.weekdays },
                  { label: "Saturday", d: form.hours.saturday },
                  { label: "Sunday", d: form.hours.sunday },
                ].map((row) => (
                  <div
                    key={row.label}
                    className="flex text-sm py-3 border-b border-gold/40 last:border-b-0"
                  >
                    <span className="w-24 font-medium">{row.label}</span>
                    <span className="text-foreground/80">{formatHours(row.d)}</span>
                  </div>
                ))}
              </div>

              <Button
                type="button"
                variant="outline"
                className={`${outlineBtn} mt-6`}
                onClick={() => setHoursOpen(true)}
              >
                Edit hours
              </Button>
            </CardContent>
          </Card>

          <Card className="bg-card border-t-4 border-t-gold">
            <CardContent className="p-6">
              <h2 className="text-lg text-primary">Profile visibility</h2>
              <span className="mt-3 inline-flex items-center gap-2 rounded-full bg-secondary px-3 py-1 text-xs font-medium text-primary">
                <span
                  className={`h-2 w-2 rounded-full ${isDraft ? "bg-primary/40" : "bg-gold"}`}
                />
                {isDraft
                  ? "Draft · Changes not published yet"
                  : "Published · Visible to customers"}
              </span>

              {isDraft && (
                <Button
                  className="w-full mt-4"
                  onClick={handlePublish}
                  disabled={dirty || publishing}
                >
                  {publishing ? "Publishing…" : "Publish changes"}
                </Button>
              )}
              {isDraft && dirty && (
                <p className="mt-2 text-xs text-muted-foreground">
                  Save your changes before publishing.
                </p>
              )}

              <Button
                type="button"
                variant="outline"
                className={`${outlineBtn} mt-4`}
                onClick={() => window.open("/salon", "_blank")}
              >
                View public profile
              </Button>
              {(isDraft || dirty) && (
                <p className="mt-2 text-xs text-muted-foreground">
                  Customers see the last published version.
                </p>
              )}
            </CardContent>
          </Card>
        </div>
      </div>
    )
  }

  return (
    <div className="min-h-screen flex flex-col bg-background">
      {/* Top bar */}
      <header className="h-16 bg-primary border-b-4 border-gold flex items-center px-8">
        <span className="w-56 font-semibold tracking-wide text-white">
          SALON / <span className="text-gold">BOOK</span>
        </span>
        <div className="flex-1 text-sm text-white/85">
          Studio &amp; Strand <span className="mx-3 text-gold">/</span>{" "}
          Business dashboard
        </div>
        <Button
          type="button"
          variant="outline"
          className="border-gold bg-transparent text-white hover:bg-white/10 hover:text-white"
          disabled={!form}
          onClick={() => setPreviewOpen(true)}
        >
          Preview salon
        </Button>
        <span className="ml-8 text-xs font-medium text-white">Jamie Lee</span>
      </header>

      <div className="flex flex-1">
        {/* Sidebar */}
        <aside className="w-56 bg-primary p-3 flex flex-col">
          <p className="px-3 pt-3 pb-4 text-[10px] tracking-wider text-gold">
            WORKSPACE
          </p>
          <div className="space-y-1">
            {nav.map((n) => (
              <NavItem
                key={n}
                active={n === "Salon profile"}
                to={n === "Services" ? "/services" : undefined}
              >
                {n}
              </NavItem>
            ))}
          </div>

          <p className="px-3 pt-12 pb-4 text-[10px] tracking-wider text-gold">
            SETTINGS
          </p>
          <div className="space-y-1">
            {settings.map((s) => (
              <NavItem key={s}>{s}</NavItem>
            ))}
          </div>

          <div className="mt-auto space-y-1 pb-4 border-t border-gold/50 pt-4">
            <NavItem>Help &amp; support</NavItem>
            <NavItem
              onClick={() => {
                localStorage.removeItem("seve_token")
                window.location.assign("/login")
              }}
            >
              Log out
            </NavItem>
          </div>
        </aside>

        {/* Main */}
        <main className="flex-1 flex flex-col">
          <div className="flex-1 p-8">
            <p className="text-[10px] tracking-wider text-muted-foreground">
              WORKSPACE / SALON PROFILE
            </p>
            <h1 className="mt-4 text-3xl text-primary">Salon profile</h1>
            <div className="mt-3 h-1 w-16 rounded bg-gold" />
            <p className="mt-3 text-sm text-muted-foreground">
              Keep your public profile accurate and up to date.
            </p>

            {content}

            {form && (
              <HoursDialog
                open={hoursOpen}
                onOpenChange={setHoursOpen}
                hours={form.hours}
                onSave={(hours) => {
                  setForm((f) => (f ? { ...f, hours } : f))
                  setNotice(null)
                }}
              />
            )}

            {form && (
              <SalonPreviewDialog
                open={previewOpen}
                onOpenChange={setPreviewOpen}
                profile={form}
              />
            )}
          </div>

          {/* Sticky footer */}
          <footer className="sticky bottom-0 border-t-2 border-gold bg-white px-8 h-16 flex items-center justify-between gap-4">
            <span
              className={`text-xs ${
                notice?.type === "error"
                  ? "text-destructive"
                  : notice?.type === "success"
                    ? "text-green-700"
                    : "text-muted-foreground"
              }`}
              role="status"
            >
              {notice?.text ??
                "Profile changes are saved as a draft until published."}
            </span>
            <Button onClick={handleSave} disabled={!form || !dirty || saving}>
              {saving ? "Saving…" : "Save changes"}
            </Button>
          </footer>
        </main>
      </div>
    </div>
  )
}