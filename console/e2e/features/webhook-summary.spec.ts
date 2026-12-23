import { test, expect } from '../fixtures/auth'
test('seven-day summary opens the selected subscription and its deliveries', async ({
  authenticatedPageWithData: page
}, info) => {
  const hook = {
    id: 'wh-1',
    name: 'Orders',
    enabled: true,
    settings: { event_types: ['contact.created'] },
    url: 'https://example.net/hook',
    secret: 'test-only',
    last_delivery_at: '2026-03-03T19:00:00Z'
  }
  await page.route('**/api/webhookSubscriptions.list*', (r) =>
    r.fulfill({ json: { subscriptions: [hook] } })
  )
  await page.route('**/api/webhookSubscriptions.eventTypes*', (r) =>
    r.fulfill({ json: { event_types: [] } })
  )
  await page.route('**/api/analytics.query*', (r) =>
    r.fulfill({ json: { data: [{ count_delivered: 9, count_failed: 1 }] } })
  )
  await page.route('**/api/webhookSubscriptions.deliveries*', (r) =>
    r.fulfill({ json: { deliveries: [], total: 0 } })
  )
  await page.goto('/console/workspace/test-workspace/settings/webhooks')
  await expect(page.getByText('90%')).toBeVisible()
  await expect(page.locator('time[datetime^="2026-03-03"]')).toBeVisible()
  await page.getByRole('button', { name: 'Orders' }).click()
  const panel = page.getByRole('dialog', { name: 'Orders' })
  await expect(panel.getByText('Send Test')).toBeVisible()
  await panel.evaluate(async (el) => {
    await Promise.allSettled(el.getAnimations({ subtree: true }).map((a) => a.finished))
  })
  await page.screenshot({ path: info.outputPath('hook.png'), animations: 'disabled' })
  const filtered = page.waitForRequest(
    (r) =>
      r.url().includes('webhookSubscriptions.deliveries') &&
      new URL(r.url()).searchParams.get('subscription_id') === hook.id
  )
  await panel.getByRole('button', { name: 'View Logs' }).click()
  await filtered
})
