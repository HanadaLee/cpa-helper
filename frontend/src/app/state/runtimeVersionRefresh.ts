const RUNTIME_VERSION_QUERY_PARAM = '__cpa_v'
const VERSION_CHECK_INTERVAL_MS = 30_000
const RELOAD_GUARD_MS = 60_000
const RELOAD_GUARD_KEY = 'cpa-helper:version-reload'

interface HealthResponse {
  version?: unknown
}

interface ReloadAttempt {
  from?: unknown
  to?: unknown
  at?: unknown
}

function normalizeVersion(value: unknown): string {
  if (typeof value !== 'string') return ''
  const version = value.trim().replace(/^v/i, '')
  return version.toLowerCase() === 'dev' ? '' : version
}

function clientVersion(): string {
  return normalizeVersion(import.meta.env.VITE_APP_VERSION)
}

export function stripRuntimeVersionMarker(): void {
  try {
    const url = new URL(window.location.href)
    if (!url.searchParams.has(RUNTIME_VERSION_QUERY_PARAM)) return
    url.searchParams.delete(RUNTIME_VERSION_QUERY_PARAM)
    window.history.replaceState(window.history.state, '', `${url.pathname}${url.search}${url.hash}`)
  } catch {
    // Leave history untouched if the current URL cannot be parsed.
  }
}

function claimReloadAttempt(fromVersion: string, toVersion: string): boolean {
  try {
    const now = Date.now()
    const raw = window.sessionStorage.getItem(RELOAD_GUARD_KEY)
    if (raw) {
      const previous = JSON.parse(raw) as ReloadAttempt
      if (
        previous.from === fromVersion
        && previous.to === toVersion
        && typeof previous.at === 'number'
        && now >= previous.at
        && now - previous.at < RELOAD_GUARD_MS
      ) {
        return false
      }
    }
    window.sessionStorage.setItem(RELOAD_GUARD_KEY, JSON.stringify({ from: fromVersion, to: toVersion, at: now }))
  } catch {
    // A blocked sessionStorage should not stop a single refresh attempt.
  }
  return true
}

function reloadForVersion(version: string): void {
  const url = new URL(window.location.href)
  url.searchParams.set(RUNTIME_VERSION_QUERY_PARAM, `${version}-${Date.now().toString(36)}`)
  window.location.replace(url.toString())
}

export function startRuntimeVersionRefresh(): () => void {
  stripRuntimeVersionMarker()
  let intervalId: number | undefined
  let checking = false
  let reloading = false
  let stopped = false

  function clearTimer(): void {
    if (intervalId !== undefined) {
      window.clearInterval(intervalId)
      intervalId = undefined
    }
  }

  function schedule(): void {
    clearTimer()
    if (stopped || document.visibilityState !== 'visible') return
    intervalId = window.setInterval(() => {
      void checkVersion()
    }, VERSION_CHECK_INTERVAL_MS)
  }

  async function checkVersion(): Promise<void> {
    if (stopped || reloading || checking || document.visibilityState !== 'visible') return
    const version = clientVersion()
    if (!version) return
    const now = Date.now()
    checking = true
    const controller = new AbortController()
    const timeoutId = window.setTimeout(() => controller.abort(), 5_000)
    try {
      const response = await fetch(`/api/health?_=${now}`, {
        method: 'GET',
        cache: 'no-store',
        credentials: 'same-origin',
        headers: { Accept: 'application/json' },
        signal: controller.signal,
      })
      if (!response.ok) return
      const payload = await response.json() as HealthResponse
      const serverVersion = normalizeVersion(payload.version)
      if (!serverVersion || serverVersion === version) return
      if (!claimReloadAttempt(version, serverVersion)) return
      reloading = true
      clearTimer()
      reloadForVersion(serverVersion)
    } catch {
      // Network and parsing failures are retried on the next check.
    } finally {
      window.clearTimeout(timeoutId)
      checking = false
    }
  }

  function handleVisibilityChange(): void {
    if (document.visibilityState === 'visible') {
      schedule()
      void checkVersion()
    } else {
      clearTimer()
    }
  }

  function handleFocus(): void {
    void checkVersion()
  }

  function handlePageShow(): void {
    void checkVersion()
  }

  function handlePageHide(): void {
    clearTimer()
  }

  schedule()
  document.addEventListener('visibilitychange', handleVisibilityChange)
  window.addEventListener('focus', handleFocus)
  window.addEventListener('pageshow', handlePageShow)
  window.addEventListener('pagehide', handlePageHide)
  void checkVersion()

  return () => {
    stopped = true
    clearTimer()
    document.removeEventListener('visibilitychange', handleVisibilityChange)
    window.removeEventListener('focus', handleFocus)
    window.removeEventListener('pageshow', handlePageShow)
    window.removeEventListener('pagehide', handlePageHide)
  }
}
