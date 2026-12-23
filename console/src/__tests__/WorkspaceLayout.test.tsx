import { describe, it, expect, vi, beforeEach } from 'vitest'
import { act, render, renderHook, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import type { ReactNode } from 'react'
import { WorkspaceLayout } from '../layouts/WorkspaceLayout'
import { AuthContext, useWorkspacePermissions, type useAuth } from '../contexts/AuthContext'
import { useNavigate } from '@tanstack/react-router'
import { isRootUser } from '../services/api/auth'
import { workspaceService } from '../services/api/workspace'

let auth: ReturnType<typeof useAuth>
const renderLayout = () =>
  render(
    <AuthContext.Provider value={auth}>
      <WorkspaceLayout />
    </AuthContext.Provider>,
  )

// Read at render time, so a test can put the layout on any route before rendering.
let currentPathname = '/console/workspace/ws1'

vi.mock('@tanstack/react-router', () => ({
  Outlet: () => <div data-testid="outlet" />,
  Link: ({ children }: { children: ReactNode }) => <a>{children}</a>,
  useParams: () => ({ workspaceId: 'ws1' }),
  useMatches: () => [{ pathname: currentPathname }],
  useNavigate: vi.fn(),
}))

vi.mock('../services/api/auth', () => ({
  isRootUser: vi.fn(),
}))

vi.mock('../services/api/workspace', () => ({
  workspaceService: {
    getMembers: vi.fn(),
    update: vi.fn(),
  },
}))

// Providers pulling in react-query and the file manager are noise here.
vi.mock('../components/contacts/ContactsCsvUploadProvider', () => ({
  ContactsCsvUploadProvider: ({ children }: { children: ReactNode }) => <>{children}</>,
}))
vi.mock('../components/file_manager/context', () => ({
  FileManagerProvider: ({ children }: { children: ReactNode }) => <>{children}</>,
}))
vi.mock('../components/LanguageSwitcher', () => ({
  LanguageSwitcher: () => null,
}))

const mockNavigate = vi.fn()

const grantAll = (value: boolean) => ({
  contacts: { read: value, write: value },
  lists: { read: value, write: value },
  templates: { read: value, write: value },
  broadcasts: { read: value, write: value },
  transactional: { read: value, write: value },
  workspace: { read: value, write: value },
  message_history: { read: value, write: value },
  blog: { read: value, write: value },
  automations: { read: value, write: value },
  llm: { read: value, write: value },
  web_analytics: { read: value, write: value },
})

const signInAsRoot = () => {
  vi.clearAllMocks()
  currentPathname = '/console/workspace/ws1'
  vi.mocked(useNavigate).mockReturnValue(mockNavigate as never)
  vi.mocked(isRootUser).mockReturnValue(true)
  auth = {
    signout: vi.fn(),
    refreshWorkspaces: vi.fn(),
    workspaces: [{ id: 'ws1', name: 'Workspace One', settings: {} }],
    user: { id: 'u1', email: 'root@example.com' },
  } as never
}

describe('WorkspaceLayout sidebar groups', () => {
  beforeEach(signInAsRoot)

  const openGroup = async (label: string) => {
    renderLayout()
    const title = await screen.findByText(label)
    await userEvent.click(title)
    return title
  }

  it('opens the web analytics dashboard when the collapsed group is clicked', async () => {
    await openGroup('Web Analytics')

    expect(mockNavigate).toHaveBeenCalledWith({
      to: '/console/workspace/$workspaceId/web-analytics/$tab',
      params: { workspaceId: 'ws1', tab: 'dashboard' },
    })
  })

  it('does not navigate when the open web analytics group is clicked shut', async () => {
    const title = await openGroup('Web Analytics')
    mockNavigate.mockClear()

    await userEvent.click(title)

    expect(mockNavigate).not.toHaveBeenCalled()
  })

  it('opens templates when the collapsed content group is clicked', async () => {
    await openGroup('Content')

    expect(mockNavigate).toHaveBeenCalledWith({
      to: '/console/workspace/$workspaceId/templates',
      params: { workspaceId: 'ws1' },
    })
  })

  it('falls back to the blog when the member cannot read templates', async () => {
    vi.mocked(isRootUser).mockReturnValue(false)
    vi.mocked(workspaceService.getMembers).mockResolvedValue({
      members: [
        {
          user_id: 'u1',
          permissions: { ...grantAll(true), templates: { read: false, write: false } },
        },
      ],
    } as never)

    await openGroup('Content')

    expect(mockNavigate).toHaveBeenCalledWith({
      to: '/console/workspace/$workspaceId/blog',
      params: { workspaceId: 'ws1' },
    })
  })
})

describe('WorkspaceLayout web analytics entries', () => {
  beforeEach(signInAsRoot)

  const selectedLabel = () => document.querySelector('.ant-menu-item-selected')?.textContent ?? null

  it('lists Annotations under the Web Analytics group', async () => {
    renderLayout()
    await userEvent.click(await screen.findByText('Web Analytics'))

    expect(screen.getByText('Annotations')).toBeInTheDocument()
  })

  it('highlights the annotations entry on the annotations route', async () => {
    // WEB_ANALYTICS_SECTIONS is the one registration TypeScript cannot catch:
    // a section missing from it falls through to the dashboard entry, so the
    // sidebar says you are somewhere you are not.
    currentPathname = '/console/workspace/ws1/web-analytics/annotations'

    renderLayout()
    await screen.findByText('Annotations')

    expect(selectedLabel()).toBe('Annotations')
  })

  it('still highlights the filters entry on the filters route', async () => {
    currentPathname = '/console/workspace/ws1/web-analytics/filters'

    renderLayout()
    await screen.findByText('Filters')

    expect(selectedLabel()).toBe('Filters')
  })
})

it('drops permissions on workspace change and ignores a late owner response', async () => {
  signInAsRoot()
  vi.mocked(isRootUser).mockReturnValue(false)
  let finish!: () => void
  vi.mocked(workspaceService.getMembers)
    .mockImplementationOnce(
      () =>
        new Promise((resolve) => {
          finish = () => resolve({ members: [{ user_id: 'u1', role: 'owner' }] } as never)
        }),
    )
    .mockResolvedValueOnce({ members: [] } as never)
  const { result, rerender } = renderHook((id: string) => useWorkspacePermissions(id), {
    initialProps: 'ws1',
    wrapper: ({ children }) => <AuthContext.Provider value={auth}>{children}</AuthContext.Provider>,
  })
  rerender('ws2')
  expect(result.current.permissions).toBeNull()
  await waitFor(() => expect(result.current.loading).toBe(false))
  await act(async () => finish())
  expect(result.current.isOwner).toBe(false)
  expect(result.current.permissions?.templates.write).toBe(false)
})
