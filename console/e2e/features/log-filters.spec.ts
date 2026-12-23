import { test, expect } from '../fixtures/auth'

for (const tab of ['incoming-webhooks', 'outgoing-webhooks']) {
  test(`${tab} keeps the selected tab and filters across reload`, async ({
    authenticatedPageWithData: page,
  }) => {
    const outgoing = tab === 'outgoing-webhooks'
    const filter = outgoing ? 'status=failed' : 'event_type=bounce'
    let filtered = 0
    await page.route('**/api/webhookSubscriptions.deliveries**', async (route) => {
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

test('opens the exact link and variation in message history', async ({
  authenticatedPageWithData: page,
}) => {
  const link = 'https://example.org/books?offer=10%25&ref=summer'
  const query = new URLSearchParams({
    tab: 'messages',
    broadcast_id: 'bc1',
    template_id: 'tpl-1',
    clicked_url: link,
  })
  const requests: URLSearchParams[] = []
  await page.route('**/api/messages.list**', (route) => {
    requests.push(new URL(route.request().url()).searchParams)
    return route.fulfill({ json: { messages: [] } })
  })
  await page.goto(`/console/workspace/test-workspace/logs?${query}`)
  await expect
    .poll(() =>
      requests.some(
        (p) =>
          p.get('clicked_url') === link &&
          p.get('broadcast_id') === 'bc1' &&
          p.get('template_id') === 'tpl-1',
      ),
    )
    .toBe(true)
})

test('last day, clickable counts, search by email, lazy message details', async ({
  authenticatedPageWithData: page,
}, info) => {
  const queries: URLSearchParams[] = []
  let previews = 0
  const stamp = new Date().toISOString()
  await page.route('**/api/templates.get**', (route) => {
    previews++
    return route.fulfill({ json: { template: null } })
  })
  await page.route('**/api/messages.count**', (route) =>
    route.fulfill({ json: { total: 9, delivered: 6, clicked: 3 } }),
  )
  await page.route('**/api/messages.list**', (route) => {
    queries.push(new URL(route.request().url()).searchParams)
    return route.fulfill({
      json: {
        messages: [
          {
            id: 'my-message',
            channel: 'email',
            template_id: 'test',
            template_version: 1,
            contact_email: 'test@example.org',
            sent_at: stamp,
            delivered_at: stamp,
            clicked_at: stamp,
            created_at: stamp,
            updated_at: stamp,
            message_data: { data: { name: 'Example Person' } },
          },
        ],
      },
    })
  })
  await page.goto('/console/workspace/test-workspace/logs')
  await page.getByRole('button', { name: 'Clicked · 3' }).click()
  await expect
    .poll(() =>
      queries.some(
        (q) =>
          q.get('is_clicked') === 'true' &&
          Math.abs(Date.parse(q.get('created_after') ?? '') - Date.now() + 86400000) < 60000,
      ),
    )
    .toBe(true)
  const find = page.getByPlaceholder('Email or message ID')
  await find.fill('test@example.org')
  await find.press('Enter')
  await expect
    .poll(() => queries.some((q) => q.get('contact_email') === 'test@example.org'))
    .toBe(true)
  expect(previews).toBe(0)
  await page.getByRole('button', { name: 'Message details my-message' }).click()
  const drawer = page.getByRole('dialog', { name: 'Message details' })
  await expect(drawer.getByText(/Example Person/)).toBeVisible()
  await expect(drawer.getByText('Delivered', { exact: true })).toBeVisible()
  await page.screenshot({ path: info.outputPath('message.png'), animations: 'disabled' })
})

test('incoming provider filter and plain text event body', async ({
  authenticatedPageWithData: page,
}) => {
  let filtered = false
  await page.route('**/api/inboundWebhookEvents.list**', (route) => {
    filtered ||= new URL(route.request().url()).searchParams.get('source') === 'brevo'
    return route.fulfill({
      json: {
        events: [
          {
            id: 'receipt0001',
            type: 'bounce',
            source: 'brevo',
            recipient_email: 'test@example.org',
            timestamp: new Date().toISOString(),
            integration_id: 'sender',
            raw_payload: 'provider text',
          },
        ],
      },
    })
  })
  await page.goto('/console/workspace/test-workspace/logs?tab=incoming-webhooks&source=brevo')
  await expect.poll(() => filtered).toBe(true)
  await page.getByText('test@example.org', { exact: true }).first().click()
  await expect(page.getByRole('dialog').getByText('provider text')).toBeVisible()
})
