import { test, expect } from '../fixtures/auth'
test('a list test warns about real changes before sending', async ({
  authenticatedPageWithData: page,
}, info) => {
  await page.goto('/console/workspace/test-workspace/templates')
  await page.getByRole('button', { name: 'Send Test Email', exact: true }).first().click()
  const dialog = page.getByRole('dialog', { name: 'Send Test Email' })
  await dialog
    .locator('.ant-form-item')
    .filter({ hasText: 'Mailing list' })
    .locator('.ant-select')
    .click()
  await page
    .locator('.ant-select-item-option-content')
    .getByText('Newsletter', { exact: true })
    .or(page.locator('.ant-select-item-option-content').filter({ hasText: /^Newsletter$/ }))
    .first()
    .click()
  await expect(dialog.getByText('This test can change the recipient’s subscription.')).toBeVisible()
  await expect(dialog.getByRole('button', { name: 'Send Test Email' })).toBeDisabled()
  await dialog.getByRole('button', { name: 'Cancel' }).hover()
  await page.screenshot({ path: info.outputPath('listtest.png'), animations: 'disabled' })
  await dialog.getByRole('button', { name: 'Cancel' }).click()
})
