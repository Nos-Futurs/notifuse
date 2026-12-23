import { test, expect } from '../fixtures/auth'
import { mockUserMeResponse, mockWorkspace } from '../fixtures/mock-data'
test('save a catch-all rule and test attribution from a link', async ({
  authenticatedPageWithData: page,
}, info) => {
  const filters = [
    {
      id: 'one',
      name: 'Default Channel',
      enabled: true,
      priority: 500,
      order: 1,
      tags: [],
      conditions: [],
      operations: [{ action: 'set_value', dimension: 'channel', value: 'General' }],
    },
  ]
  const workspace = {
    ...mockWorkspace,
    settings: { ...mockWorkspace.settings, web_analytics: { enabled: true, filters } },
  }
  await page.route('**/api/user.me*', (route) =>
    route.fulfill({ json: { ...mockUserMeResponse, workspaces: [workspace] } }),
  )
  let saved: unknown
  await page.route('**/api/workspaces.setWebAnalyticsSettings', (r) => {
    saved = r.request().postDataJSON().settings.filters[0].conditions
    return r.fulfill({ json: { success: true } })
  })
  await page.route('**/api/webAnalytics.backfillStatus*', (route) =>
    route.fulfill({ json: { backfill: null } }),
  )
  await page.goto('/console/workspace/test-workspace/web-analytics/filters')
  await page.getByText('Default Channel', { exact: true }).filter({ visible: true }).first().click()
  if (info.project.name === 'mobile') await page.getByRole('button', { name: /Edit$/ }).click()
  const editor = page.getByRole('dialog', { name: 'Edit rule' })
  await editor.getByRole('button', { name: /Test$/ }).click()
  const modal = page.getByRole('dialog', { name: 'Test rule' })
  await modal.getByPlaceholder('Paste a URL').fill('https://example.net/spring?utm_source=April')
  await expect(modal.getByPlaceholder('UTM Source')).toHaveValue('April')
  await expect(modal.getByText('Matches', { exact: true })).toBeVisible()
  await modal.evaluate(async (node) => {
    await Promise.allSettled(node.getAnimations({ subtree: true }).map((a) => a.finished))
  })
  await page.screenshot({ path: info.outputPath('attribution.png'), animations: 'disabled' })
  await page.keyboard.press('Escape')
  await editor.getByRole('button', { name: 'Save', exact: true }).click()
  await expect.poll(() => saved).toEqual([])
})
