import { afterEach, describe, expect, it, vi } from 'vitest'
import { ApiError, refreshSession, request } from './api'

const json = (status: number, body: unknown) => new Response(JSON.stringify(body), { status })
const session = { access_token: 'new', token_type: 'Bearer', expires_in: 900, user: { id: '1' } }
const noWait = () => Promise.resolve()

// Replaces fetch with one that gives these answers in order.
function answers(...responses: Response[]) {
  const fake = vi.fn(async (_url: string, _init?: RequestInit) => responses.shift() ?? json(500, {}))
  vi.stubGlobal('fetch', fake)
  return fake
}

afterEach(() => vi.unstubAllGlobals())

describe('refreshSession', () => {
  it('sends one request for calls made at the same time', async () => {
    const fetch = answers(json(200, session))

    await Promise.all([refreshSession(), refreshSession(), refreshSession()])

    expect(fetch).toHaveBeenCalledTimes(1)
  })

  it('tries again after 409', async () => {
    const fetch = answers(json(409, { error: 'retry' }), json(200, session))

    await expect(refreshSession(noWait)).resolves.toMatchObject({ access_token: 'new' })
    expect(fetch).toHaveBeenCalledTimes(2)
  })

  it('gives up after three 409s', async () => {
    const fetch = answers(json(409, {}), json(409, {}), json(409, {}))

    await expect(refreshSession(noWait)).rejects.toMatchObject({ status: 409 })
    expect(fetch).toHaveBeenCalledTimes(3)
  })
})

describe('request', () => {
  it('refreshes an expired access token and repeats the request', async () => {
    const fetch = answers(json(401, {}), json(200, session), json(200, { id: '1' }))

    await expect(request('/me', { auth: true })).resolves.toEqual({ id: '1' })

    expect(fetch.mock.calls.map(([url]) => url)).toEqual(['/api/v1/me', '/api/v1/auth/refresh', '/api/v1/me'])
    expect(fetch.mock.calls[2]?.[1]?.headers).toMatchObject({ Authorization: 'Bearer new' })
  })

  it('does not refresh when a login is refused', async () => {
    const fetch = answers(json(401, { error: 'invalid email or password' }))

    await expect(request('/auth/login', { method: 'POST' })).rejects.toThrow(
      new ApiError(401, 'invalid email or password'),
    )
    expect(fetch).toHaveBeenCalledTimes(1)
  })
})
