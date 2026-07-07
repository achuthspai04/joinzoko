import { useCallback, useEffect, useState } from 'react'
import { Send, Loader2, CheckCircle2, AlertCircle, Users, UserCheck, Zap, Clock, RefreshCw } from 'lucide-react'
import { cn } from './lib/utils'
import { countries } from './lib/countries'

const LOGO = '/62c7d8a855813ad09c39b08b_Horisontal_Digital_black_small_new.webp'
const BACKEND = 'http://localhost:8080'
const REFRESH_INTERVAL = 30_000

// ---------------------------------------------------------------------------
// Types
// ---------------------------------------------------------------------------

type Stats = {
  uniqueMembers: number
  uniqueAgents: number
  firstReplyUnder1Min: number
  firstReplyOver1Min: number
}

type SendStatus = 'idle' | 'loading' | 'success' | 'error'

// ---------------------------------------------------------------------------
// Stat card
// ---------------------------------------------------------------------------

function StatCard({
  label,
  value,
  icon: Icon,
}: {
  label: string
  value: number | null
  icon: React.ElementType
}) {
  return (
    <div className="rounded-xl border border-neutral-200 bg-white p-5 shadow-sm">
      <div className="flex items-center justify-between mb-3">
        <span className="text-sm text-neutral-500">{label}</span>
        <Icon className="w-4 h-4 text-neutral-400" strokeWidth={1.5} />
      </div>
      <p className="text-3xl font-semibold tracking-tight text-black">
        {value === null ? <span className="text-neutral-300">—</span> : value}
      </p>
    </div>
  )
}

// ---------------------------------------------------------------------------
// Send form
// ---------------------------------------------------------------------------

function SendForm() {
  const [countryDial, setCountryDial] = useState('+91')
  const [number, setNumber] = useState('')
  const [status, setStatus] = useState<SendStatus>('idle')
  const [errorMsg, setErrorMsg] = useState('')

  const isLoading = status === 'loading'

  async function handleSubmit(e: React.FormEvent) {
    e.preventDefault()
    setStatus('loading')
    setErrorMsg('')

    const recipient = (countryDial + number).replace(/\+/g, '')

    try {
      const res = await fetch(`${BACKEND}/send`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ recipient }),
      })
      const data = await res.json()
      if (data.success) {
        setStatus('success')
        setNumber('')
      } else {
        setStatus('error')
        setErrorMsg(data.message || 'Failed to send.')
      }
    } catch {
      setStatus('error')
      setErrorMsg('Could not reach backend.')
    }
  }

  return (
    <div className="rounded-xl border border-neutral-200 bg-white p-5 shadow-sm">
      <p className="text-sm font-medium text-black mb-4">Send message</p>

      {status === 'success' ? (
        <div className="flex flex-col items-center justify-center py-4 gap-2">
          <CheckCircle2 className="w-8 h-8 text-black" strokeWidth={1.5} />
          <p className="text-sm text-neutral-500">Sent</p>
          <button
            onClick={() => setStatus('idle')}
            className="text-xs text-neutral-400 underline underline-offset-2 hover:text-black transition-colors"
          >
            Send another
          </button>
        </div>
      ) : (
        <form onSubmit={handleSubmit} className="space-y-3">
          <div className="flex gap-2">
            <div className="relative">
              <select
                value={countryDial}
                onChange={e => setCountryDial(e.target.value)}
                className="h-9 appearance-none pl-2 pr-6 rounded-md border border-neutral-200 bg-white text-sm text-black focus:outline-none focus:ring-1 focus:ring-black focus:border-black"
              >
                {countries.map(c => (
                  <option key={c.code} value={c.dial}>
                    {c.flag} {c.dial}
                  </option>
                ))}
              </select>
              <span className="pointer-events-none absolute right-1.5 top-1/2 -translate-y-1/2 text-neutral-400 text-xs">▾</span>
            </div>
            <input
              type="tel"
              value={number}
              onChange={e => setNumber(e.target.value.replace(/\D/g, ''))}
              placeholder="9876543210"
              required
              maxLength={15}
              className="h-9 flex-1 min-w-0 rounded-md border border-neutral-200 bg-white px-3 text-sm text-black placeholder:text-neutral-400 focus:outline-none focus:ring-1 focus:ring-black focus:border-black"
            />
          </div>

          {errorMsg && (
            <div className="flex items-start gap-2 text-sm text-neutral-600 border border-neutral-200 rounded-md px-3 py-2">
              <AlertCircle className="w-4 h-4 mt-0.5 shrink-0 text-neutral-400" />
              <span>{errorMsg}</span>
            </div>
          )}

          <button
            type="submit"
            disabled={isLoading}
            className={cn(
              'w-full h-9 inline-flex items-center justify-center gap-2 rounded-md text-sm font-medium transition-colors bg-black text-white hover:bg-neutral-800',
              isLoading && 'opacity-60 cursor-not-allowed'
            )}
          >
            {isLoading ? <Loader2 className="w-4 h-4 animate-spin" /> : <Send className="w-4 h-4" />}
            {isLoading ? 'Sending…' : 'Send'}
          </button>
        </form>
      )}
    </div>
  )
}

// ---------------------------------------------------------------------------
// Dashboard
// ---------------------------------------------------------------------------

export default function App() {
  const [stats, setStats] = useState<Stats | null>(null)
  const [lastRefreshed, setLastRefreshed] = useState<Date | null>(null)
  const [refreshing, setRefreshing] = useState(false)

  const fetchStats = useCallback(async () => {
    setRefreshing(true)
    try {
      const res = await fetch(`${BACKEND}/stats`)
      const data: Stats = await res.json()
      setStats(data)
      setLastRefreshed(new Date())
    } catch {
      // silently fail — stale data is better than a broken UI
    } finally {
      setRefreshing(false)
    }
  }, [])

  useEffect(() => {
    fetchStats()
    const id = setInterval(fetchStats, REFRESH_INTERVAL)
    return () => clearInterval(id)
  }, [fetchStats])

  const refreshedLabel = lastRefreshed
    ? `Updated ${lastRefreshed.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })}`
    : 'Loading…'

  return (
    <div className="min-h-screen bg-neutral-50">
      {/* Header */}
      <header className="bg-white border-b border-neutral-200 px-6 py-4">
        <div className="max-w-5xl mx-auto flex items-center justify-between">
          <img src={LOGO} alt="Zoko" className="h-6 w-auto" />
          <button
            onClick={fetchStats}
            disabled={refreshing}
            className="flex items-center gap-1.5 text-xs text-neutral-400 hover:text-black transition-colors"
          >
            <RefreshCw className={cn('w-3.5 h-3.5', refreshing && 'animate-spin')} />
            {refreshedLabel}
          </button>
        </div>
      </header>

      {/* Content */}
      <main className="max-w-5xl mx-auto px-6 py-8 space-y-6">
        <div>
          <h1 className="text-base font-semibold text-black">Today's overview</h1>
          <p className="text-sm text-neutral-400 mt-0.5">Auto-refreshes every 30 seconds</p>
        </div>

        {/* Stat cards */}
        <div className="grid grid-cols-2 sm:grid-cols-4 gap-4">
          <StatCard label="Unique members" value={stats?.uniqueMembers ?? null} icon={Users} />
          <StatCard label="Unique agents" value={stats?.uniqueAgents ?? null} icon={UserCheck} />
          <StatCard label="First reply <1 min" value={stats?.firstReplyUnder1Min ?? null} icon={Zap} />
          <StatCard label="First reply >1 min" value={stats?.firstReplyOver1Min ?? null} icon={Clock} />
        </div>

        {/* Send message */}
        <div className="max-w-sm">
          <SendForm />
        </div>
      </main>
    </div>
  )
}
