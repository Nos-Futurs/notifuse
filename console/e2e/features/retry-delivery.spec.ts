import { test, expect } from '../fixtures/auth'
test('confirm a retry only for a finished campaign with rejected deliveries', async ({
  authenticatedPageWithData: page,
}, info) => {
  let request
  await page.route('**/api/messages.broadcastStats?**', (r) =>
    r.fulfill({
      json: {
        stats: {
          total_sent: 10,
          total_failed: 3,
          total_delivered: 7,
          total_opened: 5,
          total_clicked: 2,
          total_unsubscribed: 0,
          total_complained: 0,
          total_bounced: 0,
        },
      },
    }),
  )
  await page.route('**/api/broadcasts.retryFailed', (r) => {
    request = r.request().postDataJSON()
    return r.fulfill({ json: { status: 'success', requeued: 2 } })
  })
  await page.goto('/console/workspace/test-workspace/broadcasts')
  const card = page.locator('.broadcast-card').filter({ hasText: 'Product Launch' })
  await expect(card.getByText('Completed · 3 failed')).toBeVisible()
  await card.getByRole('button', { name: 'Retry failed' }).click()
  await expect(page.getByText('Retry failed deliveries from the last seven days?')).toBeVisible()
  expect(request).toBeUndefined()
  await page.screenshot({ path: info.outputPath('retry.png'), animations: 'disabled' })
  await page.locator('.ant-popconfirm').getByRole('button', { name: 'Retry failed' }).click()
  await expect(page.getByText('Requeued 2 messages')).toBeVisible()
  expect(request).toEqual({ workspace_id: 'test-workspace', id: 'bc-2' })
})
