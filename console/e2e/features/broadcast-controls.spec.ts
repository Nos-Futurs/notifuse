import { mockBroadcasts } from '../fixtures/mock-data'
import { test, expect } from '../fixtures/auth'

test('broadcast controls require confirmation and target the selected draft or schedule', async ({
  authenticatedPageWithData: page
}, info) => {
  const calls: unknown[] = []
  await page.route(/\/api\/broadcasts\.(unschedule|delete)$/, async (route) => {
    calls.push([route.request().url().split('.').pop(), route.request().postDataJSON()])
    await route.fulfill({ json: { success: true } })
  })
  await page.goto('/console/workspace/test-workspace/broadcasts')
  const confirm = page.locator('.ant-popconfirm:visible')
  const remove = page.getByRole('button', {
    name: 'Delete Broadcast',
    exact: true
  })
  await remove.click()
  await confirm.getByRole('button', { name: 'Cancel' }).click()
  await expect(confirm).toHaveCount(0)
  expect(calls).toEqual([])
  await remove.click()
  await confirm.getByRole('button', { name: 'Delete' }).click()
  await expect.poll(() => calls.length).toBe(1)
  await expect(confirm).toHaveCount(0)
  await page.getByRole('button', { name: 'Back to draft' }).click()
  await expect(confirm.getByText('Return to draft?')).toBeVisible()
  await expect(confirm).toBeInViewport({ ratio: 0.98 })
  await expect(confirm).toHaveCSS('opacity', '1')
  await confirm.evaluate(async (element) => {
    await Promise.all(element.getAnimations().map((a) => a.finished))
  })
  await page.screenshot({
    path: info.outputPath('broadcast-confirmation.png')
  })
  await confirm.getByRole('button', { name: 'Back to draft' }).click()
  await expect
    .poll(() => calls)
    .toEqual([
      ['delete', { workspace_id: 'test-workspace', id: 'bc-1' }],
      ['unschedule', { workspace_id: 'test-workspace', id: 'bc-3' }]
    ])
})

test('rates use separate tracked audiences', async ({ authenticatedPageWithData: page }) => {
  await page.route('**/api/messages.broadcastStats?**', (route) =>
    route.fulfill({
      json: {
        stats: {
          total_sent: 100,
          total_delivered: 100,
          tracked_opens: 20,
          tracked_clicks: 10,
          total_opened: 13,
          total_clicked: 3,
          total_complained: 0,
          total_unsubscribed: 0,
          total_failed: 0,
          total_bounced: 0
        }
      }
    })
  )
  await page.goto('/console/workspace/test-workspace/broadcasts')
  await expect(page.getByText(/^65(?:\.0+)?%$/).first()).toBeVisible()
  await expect(page.getByText(/^30(?:\.0+)?%$/).first()).toBeVisible()
})

test('reads recipient events directly below the broadcast metrics', async ({
  authenticatedPageWithData: page
}, info) => {
  await page.route(/\/api\/messages\.list\?/, async (route) => {
    const q = new URL(route.request().url()).searchParams
    const date = q.get('order_by')!
    expect(q.get('order')).toBe('desc')
    expect(q.get('broadcast_id')).toBe('bc-2')
    const id = q.get('cursor') || 'first'
    await route.fulfill({
      json: {
        messages: [
          {
            id,
            contact_email: date + id + '@example.org',
            [date]: '2026-03-01T10:00:00Z'
          }
        ],
        next_cursor: id === 'first' ? 'next' : ''
      }
    })
  })
  await page.goto('/console/workspace/test-workspace/broadcasts')
  const card = page.locator('.broadcast-card').filter({ hasText: 'Product Launch' })
  await card.getByRole('button', { name: /Opens/ }).click()
  await expect(card.getByText('opened_atfirst@example.org')).toBeVisible()
  await card.getByRole('button', { name: 'Load More' }).click()
  await expect(card.getByText('opened_atnext@example.org')).toBeVisible()
  await card.getByRole('button', { name: /Clicks/ }).click()
  await expect(card.getByText('clicked_atfirst@example.org')).toBeVisible()
  await expect(card.getByText('opened_atnext@example.org')).toHaveCount(0)
  await card.locator('section').scrollIntoViewIfNeeded()
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true)
  await page.screenshot({ path: info.outputPath('recipients.png') })
  await card.getByRole('button', { name: 'Close', exact: true }).click()
  await expect(card.getByText('clicked_atfirst@example.org')).toHaveCount(0)
})

test('live A/B broadcast can pause or cancel', async ({ authenticatedPageWithData: page }) => {
  const { mockBroadcasts } = await import('../fixtures/mock-data')
  const campaign = {
    ...mockBroadcasts[0],
    status: 'testing',
    test_settings: { ...mockBroadcasts[0].test_settings, enabled: true }
  }
  await page.route('**/api/broadcasts.list*', (route) =>
    route.fulfill({ json: { broadcasts: [campaign], total_count: 1 } })
  )
  await page.goto('/console/workspace/test-workspace/broadcasts')
  await page.getByRole('button', { name: 'Pause Broadcast', exact: true }).click()
  await page.getByRole('button', { name: 'Cancel', exact: true }).click()
  await page.getByRole('button', { name: 'Cancel Broadcast', exact: true }).click()
  await expect(page.getByText('Cancel broadcast?', { exact: true })).toBeVisible()
})

for (const status of ['cancelled', 'failed']) {
  test(
    'opens and deletes a ' + status + ' broadcast from its own link',
    async ({ authenticatedPageWithData: page }, info) => {
      const record = { ...mockBroadcasts[0], status, name: 'Late spring' }
      await page.route('**/api/broadcasts.list*', (r) =>
        r.fulfill({ json: { broadcasts: [record], total_count: 1 } })
      )
      await page.route('**/api/broadcasts.get*', (r) => r.fulfill({ json: { broadcast: record } }))
      let deletion
      await page.route('**/api/broadcasts.delete', (r) => {
        deletion = r.request().postDataJSON()
        return r.fulfill({ json: { success: true } })
      })
      await page.goto('/console/workspace/test-workspace/broadcasts')
      await page.getByRole('link', { name: record.name }).click()
      await expect(page).toHaveURL(/id=bc-1/)
      await page.reload()
      await page.getByRole('button', { name: 'Delete Broadcast' }).click()
      const confirm = page.locator('.ant-popconfirm:visible')
      await expect(confirm.getByText(/logs will be kept/)).toBeVisible()
      await expect(confirm).toHaveCSS('opacity', '1')
      if (status === 'failed')
        await page.screenshot({ path: info.outputPath('terminal.png'), animations: 'disabled' })
      await confirm.getByRole('button', { name: 'Delete' }).click()
      await expect(page).not.toHaveURL(/id=bc-1/)
      expect(deletion).toEqual({ workspace_id: 'test-workspace', id: record.id })
    }
  )
}
