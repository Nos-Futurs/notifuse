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
