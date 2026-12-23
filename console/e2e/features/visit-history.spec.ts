import { test, expect } from '../fixtures/auth'
import { mockWorkspace, mockUser, mockContacts } from '../fixtures/mock-data'
test('inspect contact visits and filter by referral', async ({
  authenticatedPageWithData: page
}, info) => {
  const workspace = {
    ...mockWorkspace,
    settings: { ...mockWorkspace.settings, web_analytics: { enabled: true } }
  }
  await page.route('**/api/user.me*', (r) =>
    r.fulfill({ json: { user: mockUser, workspaces: [workspace] } })
  )
  await page.route('**/api/contacts.list*', (r) => r.fulfill({ json: { contacts: mockContacts } }))
  await page.route('**/api/webAnalytics.contactVisits*', (r) => {
    const referral = new URL(r.request().url()).searchParams.get('filter') === 'email'
    const visit = {
      id: 'a',
      session_date: '2026-03-05',
      created_at: '2026-03-05T05:30:00Z',
      channel: referral ? 'Newsletter' : 'Direct',
      landing_path: '/stories',
      goal_count: 1,
      first_goal_name: 'Subscribed',
      duration_ms: 12000
    }
    return r.fulfill({
      json: {
        sessions: [visit],
        summary: {
          sessions: 2,
          email_sessions: 1,
          goal_sessions: 1,
          median_duration_ms: 12000,
          first_session: visit,
          top_pages: [{ path: '/stories', views: 2 }],
          goals: []
        }
      }
    })
  })
  await page.route('**/api/webAnalytics.contactSessionPages*', (r) =>
    r.fulfill({
      json: {
        pages: [{ entered_at: '2026-03-05T05:30:01Z', path: '/signup', duration_ms: 5000 }],
        goals: []
      }
    })
  )
  await page.goto('/console/workspace/test-workspace/contacts')
  await page.getByRole('link', { name: 'john@example.com', exact: true }).click()
  const drawer = page.getByRole('dialog', { name: 'Contact Details' })
  await drawer.getByRole('tab', { name: 'Visits' }).click()
  await drawer.getByText('Email', { exact: true }).last().click()
  await drawer.getByText(/Newsletter · 12s/).click()
  await expect(drawer.getByText('/signup', { exact: false })).toBeVisible()
  await page.screenshot({ path: info.outputPath('visits.png'), animations: 'disabled' })
})
