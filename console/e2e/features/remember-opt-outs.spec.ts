import { mockContactsResponse } from '../fixtures/mock-data'
import { test, expect } from '../fixtures/auth'

test('forgetting opt-outs requires an explicit choice', async ({
  authenticatedPageWithData: page
}, info) => {
  let payload: unknown
  await page.route('**/api/contacts.delete', (route) => {
    payload = route.request().postDataJSON()
    return route.fulfill({ json: { success: true } })
  })
  await page.goto('/console/workspace/test-workspace/contacts')
  const row = page.locator('tr').filter({ hasText: 'john@example.com' }).first()
  await row.locator('.contacts-actions-col button').first().click()
  await page.getByRole('menuitem', { name: 'Delete', exact: true }).click()
  const modal = page.getByRole('dialog', { name: 'Delete Contact' })
  const box = modal.getByRole('checkbox')
  await expect(box).not.toBeChecked()
  await box.check()
  await modal.screenshot({ path: info.outputPath('opt.png') })
  await modal.getByRole('button', { name: 'Delete', exact: true }).click()
  await expect
    .poll(() => payload)
    .toMatchObject({ email: 'john@example.com', forget_opt_outs: true })
})

test('restoring consent needs an explicit confirmation', async ({
  authenticatedPageWithData: page
}, info) => {
  const data = structuredClone(mockContactsResponse)
  data.contacts[0].contact_lists[0].status = 'unsubscribed'
  await page.route('**/api/contacts.list*', (route) => route.fulfill({ json: data }))
  let payload: unknown
  await page.route('**/api/contactLists.updateStatus*', (route) => {
    payload = route.request().postDataJSON()
    return route.fulfill({ json: { success: true } })
  })
  await page.goto('/console/workspace/test-workspace/contacts')
  await page
    .locator('.ant-table-row')
    .first()
    .locator('.contacts-actions-col button')
    .filter({ has: page.locator('svg[data-icon="eye"]') })
    .click()
  const drawer = page.getByRole('dialog', { name: 'Contact Details' })
  const restore = drawer.getByRole('button', { name: 'Resubscribe' })
  await expect(restore).toBeVisible()
  await expect.poll(async () => {
    const rect = await restore.boundingBox()
    return rect!.x + rect!.width
  }).toBeLessThanOrEqual(page.viewportSize()!.width)
  await restore.click()
  await expect(page.locator('.ant-modal-confirm-title')).toHaveText('Resubscribe this contact?')
  expect(payload).toBeUndefined()
  await expect(page.locator('.ant-modal-confirm')).toHaveCSS('opacity', '1')
  await page.screenshot({ path: info.outputPath('consent.png'), animations: 'disabled' })
  await page
    .locator('.ant-modal-confirm')
    .getByRole('button', { name: 'Resubscribe', exact: true })
    .click()
  await expect
    .poll(() => payload)
    .toMatchObject({ email: 'john@example.com', status: 'active', resubscribe: true })
})
