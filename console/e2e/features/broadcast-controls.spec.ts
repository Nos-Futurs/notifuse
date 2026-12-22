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
  await confirm.evaluate(async element => {
    await Promise.all(element.getAnimations().map(a => a.finished))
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

test('rates use separate tracked audiences', async ({authenticatedPageWithData: page}) => {
  await page.route('**/api/messages.broadcastStats?**', route => route.fulfill({ json: {stats:{
    total_sent: 100, total_delivered: 100, tracked_opens: 20, tracked_clicks: 10,
    total_opened: 13, total_clicked: 3, total_complained: 0, total_unsubscribed: 0,
    total_failed: 0, total_bounced: 0
  }}}))
  await page.goto('/console/workspace/test-workspace/broadcasts')
  await expect(page.getByText(/^65(?:\.0+)?%$/).first()).toBeVisible()
  await expect(page.getByText(/^30(?:\.0+)?%$/).first()).toBeVisible()
})
