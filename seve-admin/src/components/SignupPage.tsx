import { useState } from 'react'
import type { FormEvent } from 'react'
import { useNavigate } from '@tanstack/react-router'

import { Button, Checkbox, Field, Input, Label } from './signup-ui'
import '../signup.css'

export function SignupPage() {
  const navigate = useNavigate()
  const [name, setName] = useState('')
  const [salonName, setSalonName] = useState('')
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const [accepted, setAccepted] = useState(false)
  const [status, setStatus] = useState('')
  const [submitting, setSubmitting] = useState(false)

  async function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    setStatus('')

    if (!accepted) {
      setStatus('Please accept the Terms of Service and Privacy Policy.')
      return
    }
    if (password.length < 8) {
      setStatus('Password must be at least 8 characters.')
      return
    }

    setSubmitting(true)
    try {
      const response = await fetch('/api/v1/accounts', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          name,
          email,
          password,
        }),
      })

      const raw = await response.text()
      let data: any = null
      try {
        data = raw ? JSON.parse(raw) : null
      } catch {
        data = null
      }
      if (!response.ok) {
        throw new Error(data?.error?.message || 'We could not create your account.')
      }

      if (data?.token) localStorage.setItem('seve_token', data.token)
      setStatus('Your salon account has been created.')
      navigate({ to: '/services' })
    } catch (error) {
      setStatus(error instanceof Error ? error.message : 'We could not create your account.')
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <div className="signup-shell">
      <header className="signup-header">
        <a className="brand" href="/" aria-label="Salon / Book home">
          <span>SALON</span>
          <i>/</i>
          <strong>BOOK</strong>
          <em>Business</em>
        </a>
        <div className="header-login">
          <span>Already a partner?</span>
          <a href="/login">Log in</a>
        </div>
      </header>

      <main className="signup-main">
        <section className="signup-story" aria-label="Salon onboarding">
          <div className="story-content">
            <p className="eyebrow">FOR SALON OWNERS</p>
            <h1>
              Your salon.
              <br />
              One place to run it.
            </h1>
            <div className="accent-rule" />
            <p className="story-description">
              Manage bookings, services and your team.
              <br />
              Make more time for your clients.
            </p>

            <ol className="onboarding-list">
              <li><span>01</span> Build your salon profile</li>
              <li><span>02</span> Add services and invite your team</li>
              <li><span>03</span> Open your calendar for bookings</li>
            </ol>
          </div>
        </section>

        <section className="signup-panel">
          <form className="signup-card" onSubmit={handleSubmit}>
            <h2>Create your salon account</h2>
            <p className="form-intro">Start with the basics. Set up your profile next.</p>

            <Field>
              <Label htmlFor="full-name">Your full name</Label>
              <Input
                id="full-name"
                type="text"
                value={name}
                onChange={(event) => setName(event.target.value)}
                placeholder="Jamie Lee"
                required
              />
            </Field>

            <Field>
              <Label htmlFor="salon-name">Salon name</Label>
              <Input
                id="salon-name"
                type="text"
                value={salonName}
                onChange={(event) => setSalonName(event.target.value)}
                placeholder="Studio & Strand"
                required
              />
            </Field>

            <Field>
              <Label htmlFor="work-email">Work email</Label>
              <Input
                id="work-email"
                type="email"
                value={email}
                onChange={(event) => setEmail(event.target.value)}
                placeholder="jamie@studioandstrand.co.uk"
                required
              />
            </Field>

            <Field>
              <Label htmlFor="password">Password</Label>
              <Input
                id="password"
                type="password"
                value={password}
                onChange={(event) => setPassword(event.target.value)}
                placeholder="Create a secure password"
                minLength={8}
                required
              />
              <small>Use at least 8 characters.</small>
            </Field>

            <Field className="terms-check">
              <Checkbox
                id="terms"
                type="checkbox"
                checked={accepted}
                onChange={(event) => setAccepted(event.target.checked)}
              />
              <Label htmlFor="terms">I agree to the Terms of Service and Privacy Policy.</Label>
            </Field>

            {status && (
              <p className={status.includes('created') ? 'form-status success' : 'form-status'}>
                {status}
              </p>
            )}

            <Button type="submit" disabled={submitting} className="signup-submit">
              {submitting ? 'Creating account...' : 'Create account'}
            </Button>

            <p className="next-step">
              Next: Salon profile <b>→</b> Services <b>→</b> Team <b>→</b> Calendar
            </p>
          </form>
        </section>
      </main>

      <footer className="signup-footer">
        <div>
          <span>SALON / BOOK</span>
          <i>•</i>
          <span>Business access wireframe</span>
        </div>
        <nav aria-label="Footer">
          <a href="/help">Help</a>
          <a href="/privacy">Privacy</a>
          <a href="/terms">Terms</a>
        </nav>
      </footer>
    </div>
  )
}
