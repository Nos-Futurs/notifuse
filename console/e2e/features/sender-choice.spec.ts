import { test, expect } from '../fixtures/auth'
import { mockBroadcasts } from '../fixtures/mock-data'
test('repair a missing sender without resuming the campaign', async ({
  authenticatedPageWithData: page,
}, info) => {
  const source = mockBroadcasts[0]
  const campaign = {
    ...source,
    status: 'paused',
    test_settings: {
      ...source.test_settings,
      variations: [{ variation_name: 'A', template_id: 'tpl-2', sender_id: 'removed' }],
    },
  }
  await page.route('**/api/broadcasts.list*', (route) =>
    route.fulfill({ json: { broadcasts: [campaign], total_count: 1 } }),
  )
  const calls: string[] = []
  await page.route('**/api/broadcasts.update', (r) => {
    calls.push(r.request().postDataJSON().test_settings.variations[0].sender_id ?? 'template')
    return r.fulfill({ json: { broadcast: campaign } })
  })
  await page.goto('/console/workspace/test-workspace/broadcasts')
  await page.getByRole('button', { name: 'Change sender' }).first().click()
  const modal = page.getByRole('dialog', { name: 'Change sender' })
  await expect(modal.getByText('Sender unavailable')).toBeVisible()
  await modal.locator('.ant-select').click()
  await page.getByText('Use template sender', { exact: true }).last().click()
  await modal.getByRole('button', { name: 'Save' }).hover()
  await page.screenshot({ path: info.outputPath('sender.png'), animations: 'disabled' })
  await modal.getByRole('button', { name: 'Save' }).click()
  await expect.poll(() => calls).toEqual(['template'])
})
