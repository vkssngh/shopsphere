// Everything that talks to the Go API.

export type Role = 'customer' | 'admin'

export interface User {
  id: string
  email: string
  role: Role
}

// The field names are the JSON names the API sends.
export interface Session {
  access_token: string
  token_type: 'Bearer'
  expires_in: number
  user: User
}

export class ApiError extends Error {
  readonly status: number

  constructor(status: number, message: string) {
    super(message)
    this.status = status
  }
}

interface Options {
  method?: 'GET' | 'POST'
  body?: object
  /** Send the access token, and refresh it once if it has expired. */
  auth?: boolean
  /** Cancels the request when its result is no longer wanted. */
  signal?: AbortSignal
}

// Kept only in memory, never in localStorage, so it is gone after a reload.
let accessToken: string | null = null
let sessionLost: () => void = () => {}

/** Registers what to do when the API says the login is over. */
export function onSessionLost(handler: () => void) {
  sessionLost = handler
}

function send(path: string, { method = 'GET', body, auth, signal }: Options) {
  const headers: Record<string, string> = {}
  if (method === 'POST') {
    headers['Content-Type'] = 'application/json'
    headers['X-CSRF-Protection'] = '1'
  }
  if (auth && accessToken) {
    headers.Authorization = `Bearer ${accessToken}`
  }
  return fetch(`/api/v1${path}`, {
    method,
    headers,
    signal,
    body: method === 'POST' ? JSON.stringify(body ?? {}) : undefined,
  })
}

// fetch does not throw for 4xx or 5xx, so it is checked here.
async function read<T>(res: Response): Promise<T> {
  if (res.status === 204) {
    return undefined as T
  }
  const data: unknown = await res.json().catch(() => null)
  if (!res.ok) {
    const message = (data as { error?: string } | null)?.error
    throw new ApiError(res.status, message ?? `Request failed (${res.status})`)
  }
  return data as T
}

export async function request<T>(path: string, options: Options = {}): Promise<T> {
  let res = await send(path, options)
  if (res.status === 401 && options.auth) {
    await refreshSession()
    res = await send(path, options)
  }
  return read<T>(res)
}

export async function login(email: string, password: string): Promise<User> {
  const session = await request<Session>('/auth/login', { method: 'POST', body: { email, password } })
  accessToken = session.access_token
  return session.user
}

export function register(email: string, password: string) {
  return request<User>('/auth/register', { method: 'POST', body: { email, password } })
}

export async function logout() {
  await request<void>('/auth/logout', { method: 'POST' })
  accessToken = null
}

export async function logoutAll() {
  await request<void>('/auth/logout-all', { method: 'POST', auth: true })
  accessToken = null
}

export async function changePassword(current: string, next: string) {
  await request<void>('/auth/password', {
    method: 'POST',
    auth: true,
    body: { current_password: current, new_password: next },
  })
  accessToken = null
}

const sleep = (ms: number) => new Promise<void>((resolve) => setTimeout(resolve, ms))

let inFlight: Promise<Session> | null = null

/**
 * Gets a new access token with the refresh cookie. A refresh token works only
 * once, so calls made at the same time share one request (AD-24).
 */
export function refreshSession(wait = sleep): Promise<Session> {
  inFlight ??= withTabLock(() => refreshWithRetry(wait)).finally(() => {
    inFlight = null
  })
  return inFlight
}

// Web Locks let only one tab of this site refresh at a time.
async function withTabLock<T>(work: () => Promise<T>): Promise<T> {
  if (typeof navigator !== 'undefined' && navigator.locks) {
    return (await navigator.locks.request('shopsphere-refresh', work)) as T
  }
  return work()
}

async function refreshWithRetry(wait: typeof sleep): Promise<Session> {
  // 409 means "just rotated". Try again soon, then once after the grace period.
  for (const delay of [500, 10_000]) {
    try {
      return await refreshOnce()
    } catch (error) {
      if (!(error instanceof ApiError && error.status === 409)) {
        throw error
      }
      await wait(delay)
    }
  }
  return refreshOnce()
}

async function refreshOnce(): Promise<Session> {
  try {
    const session = await read<Session>(await send('/auth/refresh', { method: 'POST' }))
    accessToken = session.access_token
    return session
  } catch (error) {
    if (error instanceof ApiError && error.status === 401) {
      accessToken = null
      sessionLost()
    }
    throw error
  }
}
