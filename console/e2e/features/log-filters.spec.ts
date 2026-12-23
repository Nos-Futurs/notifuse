import { test, expect } from '../fixtures/auth'

for (const tab of ['incoming-webhooks', 'outgoing-webhooks']) {
  test(`${tab} keeps the selected tab and filters across reload`, async ({
    authenticatedPageWithData: page
  }) => {
    const outgoing = tab === 'outgoing-webhooks'
    const filter = outgoing ? 'status=failed' : 'event_type=bounce'
    let filtered = 0
    await page.route('**/api/webhookSubscriptions.deliveries**', async route => {
      if (new URL(route.request().url()).searchParams.get('status') === 'failed') filtered++
      await route.fulfill({ json: { deliveries: [], total: 0 } })
    })
    await page.goto(`/console/workspace/test-workspace/logs?tab=${tab}&${filter}`)
    for (const count of [1, 2]) {
      const current = page.getByRole('tab', { selected: true })
      await expect(current).toContainText(outgoing ? 'Outgoing' : 'Incoming')
      if (outgoing) await expect.poll(() => filtered).toBeGreaterThanOrEqual(count)
      await expect(page).toHaveURL(new RegExp(`tab=${tab}.*${filter}`))
      if (count === 1) await page.reload()
    }
  })
}
