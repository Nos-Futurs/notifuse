import { test, expect } from '../fixtures/auth'
import { mockUser, mockWorkspace } from '../fixtures/mock-data'

test('automated traffic can be explored by landing page, browser and country', async ({
  authenticatedPageWithData: page
}, info) => {
  const workspace = {
    ...mockWorkspace,
    settings: { ...mockWorkspace.settings, web_analytics: { enabled: true } }
  }
  await page.route('**/api/user.me*', (route) =>
    route.fulfill({ json: { user: mockUser, workspaces: [workspace] } })
  )
  await page.route('**/api/analytics.query*', async (route) => {
    const { query } = route.request().postDataJSON()
    const targeted = query.filters?.some(
      (f: { member: string; values: string[] }) =>
        f.member === 'traffic_type' && f.values[0] === 'automated'
    )
    const row = targeted
      ? { landing_path: '/stories', browser: 'CrawlAgent', country: 'FR', sessions: 25 }
      : { sessions: 100, automated_sessions: 25, automated_share: 25 }
    return route.fulfill({
      json: { data: query.timeDimensions?.length ? [] : [row], meta: { total: 1 } }
    })
  })
  await page.goto('/console/workspace/test-workspace/web-analytics/dashboard')
  const card = page.getByRole('region', { name: 'Automated traffic' })
  await expect(card.getByText('25%')).toBeVisible()
  await expect(card.getByText('/stories')).toBeVisible()
  await card.getByText('Browsers').click()
  await expect(card.getByText('CrawlAgent')).toBeVisible()
  await card.getByText('Countries').click()
  await expect(card.getByText('France')).toBeVisible()
  await card.screenshot({ path: info.outputPath('traffic.png') })
})
