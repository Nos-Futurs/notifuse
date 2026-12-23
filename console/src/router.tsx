import { useEffect } from 'react'
import {
  createRootRoute,
  createRoute,
  redirect,
  useParams,
  useNavigate
} from '@tanstack/react-router'
import { RootLayout } from './layouts/RootLayout'
import { WorkspaceLayout } from './layouts/WorkspaceLayout'
import {
  DATE_PRESETS,
  type ComparisonMode,
  type DatePreset
} from './components/web_analytics/lib/types'
import { WEB_ANALYTICS_TABS, type WebAnalyticsSearch } from './components/web_analytics/context'
import { createRouter, lazyRouteComponent } from '@tanstack/react-router'

export interface ContactsSearch {
  contact?: string
  manage?: "lists"
  email?: string
  external_id?: string
  tracking_opens_consent?: string
  tracking_clicks_consent?: string
  first_name?: string
  last_name?: string
  full_name?: string
  phone?: string
  country?: string
  language?: string
  list_id?: string
  contact_list_status?: string
  segments?: string[]
  limit?: number
}

export interface SignInSearch {
  email?: string
  // OIDC failure flag (non-secret enum). The success one-time code arrives in the
  // URL fragment (#oidc_code=…), which is NOT a search param, so it is not listed here.
  oidc_error?: string
}

export interface AcceptInvitationSearch {
  token?: string
}

export interface BlogSearch {
  status?: string
  category_id?: string
}

export interface FileManagerSearch {
 file?:string
  path?: string
}

export interface BroadcastsSearch {
  id?: string
  status?: string
  q?: string
}

export interface TemplatesSearch {
  preview?:string
  category?: string
  q?: string
}

// Create the root route
const rootRoute = createRootRoute({
  component: RootLayout
})

// Create the index route
const indexRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/console/',
  component: lazyRouteComponent(() => import('./pages/DashboardPage'), 'DashboardPage')
})

// Create the signin route
const signinRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/console/signin',
  component: lazyRouteComponent(() => import('./pages/SignInPage'), 'SignInPage'),
  validateSearch: (search: Record<string, unknown>): SignInSearch => ({
    email: search.email as string | undefined,
    oidc_error: typeof search.oidc_error === 'string' ? search.oidc_error : undefined
  })
})

// Create the logout route
const logoutRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/console/logout',
  component: lazyRouteComponent(() => import('./pages/LogoutPage'), 'LogoutPage')
})

// Create the setup wizard route
const setupRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/console/setup',
  component: lazyRouteComponent(() => import('./pages/SetupWizard'))
})

// Create the accept invitation route
const acceptInvitationRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/console/accept-invitation',
  component: lazyRouteComponent(
    () => import('./pages/AcceptInvitationPage'),
    'AcceptInvitationPage'
  ),
  validateSearch: (search: Record<string, unknown>): AcceptInvitationSearch => ({
    token: search.token as string | undefined
  })
})

// Create the workspace create route
const workspaceCreateRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/console/workspace/create',
  component: lazyRouteComponent(() => import('./pages/CreateWorkspacePage'), 'CreateWorkspacePage')
})

// Create the workspace route
const workspaceRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/console/workspace/$workspaceId',
  component: WorkspaceLayout
})

// Create the default workspace route (redirects to analytics/dashboard)
const workspaceIndexRoute = createRoute({
  getParentRoute: () => workspaceRoute,
  path: '/',
  component: lazyRouteComponent(() => import('./pages/AnalyticsPage'), 'AnalyticsPage')
})

// Create workspace child routes
const workspaceBroadcastsRoute = createRoute({
  getParentRoute: () => workspaceRoute,
  path: '/broadcasts',
  component: lazyRouteComponent(() => import('./pages/BroadcastsPage'), 'BroadcastsPage'),
  validateSearch: (search: Record<string, unknown>): BroadcastsSearch => {
    // Repeated query keys (?status=a&status=b) parse to arrays; coerce to a
    // single value, trim, and drop empties so the page always sees a clean
    // string or undefined.
    const normalize = (value: unknown): string | undefined => {
      const single = Array.isArray(value) ? value[0] : value
      if (typeof single !== 'string') return undefined
      const trimmed = single.trim()
      return trimmed === '' ? undefined : trimmed
    }
    return { id: normalize(search.id), status: normalize(search.status), q: normalize(search.q) }
  }
})

const workspaceAutomationsRoute = createRoute({
  getParentRoute: () => workspaceRoute,
  path: '/automations',
  component: lazyRouteComponent(() => import('./pages/AutomationsPage'), 'AutomationsPage')
})

const workspaceListsRoute = createRoute({
  getParentRoute: () => workspaceRoute,
  path: '/lists',
  component: lazyRouteComponent(() => import('./pages/ListsPage'), 'ListsRoute')
})

export const workspaceFileManagerRoute = createRoute({
  getParentRoute: () => workspaceRoute,
  path: '/file-manager',
  component: lazyRouteComponent(() => import('./pages/FileManagerPage'), 'FileManagerPage'),
  validateSearch: (search: Record<string, unknown>): FileManagerSearch => ({
    file:typeof search.file==="string"?search.file:undefined,path: typeof search.path==="string"?search.path:undefined
  })
})

const workspaceTransactionalNotificationsRoute = createRoute({
  getParentRoute: () => workspaceRoute,
  path: '/transactional-notifications',
  component: lazyRouteComponent(
    () => import('./pages/TransactionalNotificationsPage'),
    'TransactionalNotificationsPage'
  )
})

const workspaceLogsRoute = createRoute({
  getParentRoute: () => workspaceRoute,
  path: '/logs',
  validateSearch: (search: Record<string, unknown>) =>
    search as Record<string, unknown> & { tab?: string; is_failed?: string },
  component: lazyRouteComponent(() => import('./pages/LogsPage'), 'LogsPage')
})

export const workspaceContactsRoute = createRoute({
  getParentRoute: () => workspaceRoute,
  path: '/contacts',
  component: lazyRouteComponent(() => import('./pages/ContactsPage'), 'ContactsPage'),
  validateSearch: (search: Record<string, unknown>): ContactsSearch => ({
    manage: search.manage==="lists"?"lists":undefined,
    contact: typeof search.contact === "string" && search.contact.includes("@") ? search.contact : undefined,
    email: search.email as string | undefined,
    external_id: search.external_id as string | undefined,
    tracking_opens_consent: search.tracking_opens_consent as string | undefined,
    tracking_clicks_consent: search.tracking_clicks_consent as string | undefined,
    first_name: search.first_name as string | undefined,
    last_name: search.last_name as string | undefined,
    full_name: search.full_name as string | undefined,
    phone: search.phone as string | undefined,
    country: search.country as string | undefined,
    language: search.language as string | undefined,
    list_id: search.list_id as string | undefined,
    contact_list_status: search.contact_list_status as string | undefined,
    segments: Array.isArray(search.segments)
      ? (search.segments as string[])
      : search.segments
        ? [search.segments as string]
        : undefined,
    limit: search.limit ? Number(search.limit) : 10
  })
})

// eslint-disable-next-line react-refresh/only-export-components -- Internal redirect component
const WorkspaceSettingsRedirect = () => {
  const { workspaceId } = useParams({
    from: '/console/workspace/$workspaceId/settings'
  })
  const navigate = useNavigate()

  useEffect(() => {
    navigate({
      to: '/console/workspace/$workspaceId/settings/$section',
      params: { workspaceId, section: 'team' },
      replace: true
    })
  }, [workspaceId, navigate])

  return null
}

const workspaceSettingsRedirectRoute = createRoute({
  getParentRoute: () => workspaceRoute,
  path: '/settings',
  component: WorkspaceSettingsRedirect
})

const workspaceSettingsRoute = createRoute({
  getParentRoute: () => workspaceRoute,
  path: '/settings/$section',
  component: lazyRouteComponent(
    () => import('./pages/WorkspaceSettingsPage'),
    'WorkspaceSettingsPage'
  )
})

const workspaceTemplatesRoute = createRoute({
  getParentRoute: () => workspaceRoute,
  path: '/templates',
  component: lazyRouteComponent(() => import('./pages/TemplatesPage'), 'TemplatesPage'),
  validateSearch: (search: Record<string, unknown>): TemplatesSearch => {
    // The default JSON.parse-based search parser coerces number/boolean-looking
    // values (?q=123 -> number, ?q=a&q=b -> array), and the search box calls
    // .trim() on q. Coerce every param to a clean string or undefined so a
    // hand-written or shared URL can never feed a non-string into the page.
    const normalize = (value: unknown): string | undefined => {
      const single = Array.isArray(value) ? value[0] : value
      if (typeof single !== 'string') return undefined
      const trimmed = single.trim()
      return trimmed === '' ? undefined : trimmed
    }
    return { preview:normalize(search.preview),category: normalize(search.category), q: normalize(search.q) }
  }
})

const workspaceAnalyticsRoute = createRoute({
  getParentRoute: () => workspaceRoute,
  path: '/analytics',
  component: lazyRouteComponent(() => import('./pages/AnalyticsPage'), 'AnalyticsPage')
})

// eslint-disable-next-line react-refresh/only-export-components -- Internal redirect component
const WebAnalyticsRedirect = () => {
  const { workspaceId } = useParams({
    from: '/console/workspace/$workspaceId/web-analytics'
  })
  const navigate = useNavigate()

  useEffect(() => {
    navigate({
      to: '/console/workspace/$workspaceId/web-analytics/$tab',
      params: { workspaceId, tab: 'dashboard' },
      replace: true
    })
  }, [workspaceId, navigate])

  return null
}

const workspaceWebAnalyticsRedirectRoute = createRoute({
  getParentRoute: () => workspaceRoute,
  path: '/web-analytics',
  component: WebAnalyticsRedirect
})

const workspaceWebAnalyticsLiveRoute = createRoute({
  getParentRoute: () => workspaceRoute,
  path: '/web-analytics/live',
  component: lazyRouteComponent(
    () => import('./pages/WebAnalyticsLivePage'),
    'WebAnalyticsLivePage'
  )
})

const workspaceWebAnalyticsRoute = createRoute({
  getParentRoute: () => workspaceRoute,
  path: '/web-analytics/$tab',
  component: lazyRouteComponent(() => import('./pages/WebAnalyticsPage'), 'WebAnalyticsPage'),
  // An unknown section used to render the dashboard under whatever URL was
  // typed, so the address bar and the highlighted sidebar entry disagreed.
  // Rewrite it instead, and replace so Back leaves the section entirely.
  beforeLoad: ({ params }) => {
    if (!(WEB_ANALYTICS_TABS as readonly string[]).includes(params.tab)) {
      throw redirect({
        to: '/console/workspace/$workspaceId/web-analytics/$tab',
        params: { workspaceId: params.workspaceId, tab: 'dashboard' },
        replace: true
      })
    }
  },
  // Without coercion a numeric-looking value arrives as a number and the
  // string handling downstream (JSON.parse, split) throws on it.
  validateSearch: (search: Record<string, unknown>): WebAnalyticsSearch => {
    const text = (value: unknown): string | undefined => {
      if (value === undefined || value === null) return undefined
      const trimmed = String(value).trim()
      return trimmed === '' ? undefined : trimmed
    }
    const period = text(search.period)
    const comparison = text(search.comparison)
    const minSessions = Number(search.minSessions)

    return {
      period:
        period && DATE_PRESETS.includes(period as DatePreset) ? (period as DatePreset) : undefined,
      timezone: text(search.timezone),
      comparison:
        comparison === 'previous_period' || comparison === 'previous_year' || comparison === 'none'
          ? (comparison as ComparisonMode)
          : undefined,
      customStart: text(search.customStart),
      customEnd: text(search.customEnd),
      filters: text(search.filters),
      metricFilters: text(search.metricFilters),
      minSessions: Number.isFinite(minSessions) && minSessions >= 1 ? Math.floor(minSessions) : undefined,
      dimensions: text(search.dimensions),
      tag: text(search.tag)
    }
  }
})

const workspaceNewSegmentRoute = createRoute({
  getParentRoute: () => workspaceRoute,
  path: '/debug-segment',
  component: lazyRouteComponent(() => import('./pages/DebugSegmentPage'), 'DebugSegmentPage')
})

const workspaceBlogRoute = createRoute({
  getParentRoute: () => workspaceRoute,
  path: '/blog',
  component: lazyRouteComponent(() => import('./pages/BlogPage'), 'BlogPage'),
  validateSearch: (search: Record<string, unknown>): BlogSearch => ({
    status: search.status as string | undefined,
    category_id: search.category_id as string | undefined
  })
})

// Create the router
const routeTree = rootRoute.addChildren([
  indexRoute,
  signinRoute,
  logoutRoute,
  setupRoute,
  acceptInvitationRoute,
  workspaceCreateRoute,
  workspaceRoute.addChildren([
    workspaceIndexRoute,
    workspaceBroadcastsRoute,
    workspaceAutomationsRoute,
    workspaceContactsRoute,
    workspaceListsRoute,
    workspaceTransactionalNotificationsRoute,
    workspaceLogsRoute,
    workspaceFileManagerRoute,
    workspaceSettingsRedirectRoute,
    workspaceSettingsRoute,
    workspaceTemplatesRoute,
    workspaceAnalyticsRoute,
    workspaceWebAnalyticsRedirectRoute,
    workspaceWebAnalyticsLiveRoute,
    workspaceWebAnalyticsRoute,
    workspaceNewSegmentRoute,
    workspaceBlogRoute
  ])
])

// Create and export the router with explicit type
export const router = createRouter({
  routeTree
})

declare module '@tanstack/react-router' {
  interface Register {
    router: typeof router
  }
}
