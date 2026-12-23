import { expect, it, vi, afterEach } from 'vitest'
import { api } from './client'
vi.mock('../../router', () => ({ router: { navigate: vi.fn() } }))
afterEach(() => {
  vi.unstubAllGlobals()
  localStorage.removeItem('auth_token')
})
it.each(['workspaces.verifyInvitationToken', 'workspaces.acceptInvitation', 'user.me'])(
  'isolates session failures on %s',
  async (endpoint) => {
    localStorage.setItem('auth_token', 'signed-in')
    vi.stubGlobal(
      'fetch',
      vi.fn(async () => new Response('{}', { status: 401 })),
    )
    await expect(api.post('/api/' + endpoint, {})).rejects.toMatchObject({ status: 401 })
    expect(localStorage.getItem('auth_token')).toBe(endpoint === 'user.me' ? null : 'signed-in')
  },
)
