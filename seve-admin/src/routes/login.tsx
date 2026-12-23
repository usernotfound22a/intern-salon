import { useState } from "react"
import type { FormEvent } from "react"
import { createFileRoute, useNavigate } from "@tanstack/react-router"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { Checkbox } from "@/components/ui/checkbox"

export const Route = createFileRoute("/login")({ component: LoginPage })

const steps = [
  "Build your salon profile",
  "Add services and invite your team",
  "Open your calendar for bookings",
]

function LoginPage() {
  const navigate = useNavigate()
  const [email, setEmail] = useState("")
  const [password, setPassword] = useState("")
  const [error, setError] = useState("")
  const [submitting, setSubmitting] = useState(false)

  async function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    setError("")
    setSubmitting(true)
    try {
      const response = await fetch("/api/v1/sessions", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ email, password }),
      })
      const raw = await response.text()
      let data: any = null
      try {
        data = raw ? JSON.parse(raw) : null
      } catch {
        data = null
      }
      if (!response.ok) {
        throw new Error(data?.error?.message || "We could not log you in.")
      }
      if (data?.token) localStorage.setItem("seve_token", data.token)
      navigate({ to: "/services" })
    } catch (err) {
      setError(err instanceof Error ? err.message : "We could not log you in.")
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <div className="min-h-screen flex flex-col bg-background">
      {/* Header */}
      <header className="flex items-center justify-between bg-primary px-9 py-5 border-b-4 border-gold">
        <span className="font-semibold tracking-wide text-white">
          SALON / <span className="text-gold">BOOK</span>
          <span className="ml-4 text-sm font-normal text-white/80">
            Business
          </span>
        </span>
        <span className="flex items-center gap-3 text-sm text-white/90">
          New to Salon / Book?
          <a
            href="/"
            className="rounded-lg border border-white px-4 py-1.5 font-medium text-white hover:bg-white/10"
          >
            Create an account
          </a>
        </span>
      </header>

      <main className="grid flex-1 md:grid-cols-[40%_60%]">
        {/* Left panel */}
        <aside className="hidden md:flex flex-col bg-primary p-10 text-white">
          <p className="text-xs uppercase tracking-wider text-gold">
            For salon owners
          </p>
          <h1 className="mt-8 text-[32px] leading-tight text-white">
            Welcome back.
            <br />
            Your day starts here.
          </h1>
          <span className="mt-4 block h-1 w-14 rounded bg-gold" />
          <p className="mt-6 text-sm text-white/80">
            Manage bookings, services and your team. Make more time for your
            clients.
          </p>
          <ol className="mt-12 space-y-3">
            {steps.map((s, i) => (
              <li
                key={s}
                className="rounded-lg border border-gold/60 bg-white/5 px-4 py-3 text-sm font-medium"
              >
                <span className="mr-3 text-gold">0{i + 1}</span>
                {s}
              </li>
            ))}
          </ol>
        </aside>

        {/* Form */}
        <section className="flex items-center justify-center bg-background p-8">
          <form
            className="w-full max-w-md space-y-5 rounded-xl border-t-4 border-gold bg-card p-8 shadow-sm"
            onSubmit={handleSubmit}
          >
            <div>
              <h2 className="text-[30px] text-primary">
                Log in to your dashboard
              </h2>
              <span className="mt-2 block h-1 w-12 rounded bg-gold" />
              <p className="mt-3 text-sm text-muted-foreground">
                Enter your business account details to continue.
              </p>
            </div>

            <div className="space-y-2">
              <Label htmlFor="email" className="font-medium text-[13px]">
                Work email
              </Label>
              <Input
                id="email"
                type="email"
                value={email}
                onChange={(event) => setEmail(event.target.value)}
                placeholder="you@salon.co.uk"
                className="h-11 bg-white border-gold/70"
                required
              />
            </div>

            <div className="space-y-2">
              <Label htmlFor="password" className="font-medium text-[13px]">
                Password
              </Label>
              <Input
                id="password"
                type="password"
                value={password}
                onChange={(event) => setPassword(event.target.value)}
                className="h-11 bg-white border-gold/70"
                required
              />
            </div>

            <div className="flex items-center justify-between text-[13px]">
              <label className="flex items-center gap-2">
                <Checkbox /> Keep me logged in
              </label>
              <a href="#" className="font-medium text-primary">
                Forgot password?
              </a>
            </div>

            {error && (
              <p className="text-xs text-destructive" role="alert">
                {error}
              </p>
            )}

            <Button type="submit" disabled={submitting} className="w-full h-11">
              {submitting ? "Logging in…" : "Log in"}
            </Button>
            <div className="text-center text-xs text-muted-foreground">or</div>
            <Button type="button" variant="outline" className="w-full h-11">
              Continue with Google
            </Button>
            <p className="text-center text-xs text-muted-foreground">
              Having trouble? Contact support
            </p>
          </form>
        </section>
      </main>
    </div>
  )
}