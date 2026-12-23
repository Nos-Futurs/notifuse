import { test, expect } from '../fixtures/auth'

test('audit filters persist and apply to the export', async ({
  authenticatedPageWithData: page
}, info) => {
  let exported: unknown
  await page.route('**/api/auditLogs.*', async (route) => {
    const url = new URL(route.request().url())
    if (url.pathname.endsWith('.export')) {
      exported = route.request().postDataJSON()
      return route.fulfill({ contentType: 'text/csv', body: 'id,action\n1,lists.list' })
    }
    const action = 'lists.list'
    if (url.pathname.endsWith('.actions'))
      return route.fulfill({ json: { actions: [{ action, category: 'lists' }] } })
    return route.fulfill({
      json: {
        logs: [
          {
            id: '1',
            actor_name: 'Pat',
            actor_type: 'user',
            actor_id: 'u1',
            action,
            occurred_at: '2026-04-04T12:23:00Z',
            status_code: 200,
            request_id: 'req-test'
          }
        ],
        retention_days: 30
      }
    })
  })
  await page.goto('/console/workspace/test-workspace/logs?tab=audit&resource=lists')
  await expect(page.getByText('Viewed lists')).toBeVisible()
  await expect(page.getByText('Pat', { exact: true })).toBeVisible()
  await page.getByPlaceholder('Actor ID').fill('u1')
  await page.getByPlaceholder('Actor ID').press('Enter')
  await expect(page).toHaveURL(/actor_id=u1/)
  await page.reload()
  await expect(page.getByPlaceholder('Actor ID')).toHaveValue('u1')
  await page.locator('.ant-table-row-expand-icon').first().click()
  await expect(page.getByText(/req-test/)).toBeVisible()
  await expect(page.getByRole('button', { name: 'Retention' })).toBeEnabled()
  await page.screenshot({ path: info.outputPath('audit.png') })
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(
    page.viewportSize()!.width
  )
  await page.getByRole('button', { name: 'Retention' }).click()
  await expect(page.getByRole('spinbutton')).toHaveValue('30')
  await page.keyboard.press('Escape')
  await page.getByRole('button', { name: 'Export CSV' }).click()
  await expect
    .poll(() => exported)
    .toMatchObject({
      actor_id: 'u1',
      resource: 'lists',
      format: 'csv',
      workspace_id: 'test-workspace'
    })
})
