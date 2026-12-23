import { test, expect } from '../fixtures/auth'
test('edit and preview a text alternative', async ({ authenticatedPage: page }, info) => {
  await page.route('**/api/templates.compile', (r) => {
    const req = r.request().postDataJSON()
    return r.fulfill({
      json: {
        success: true,
        html: '<p>Oak</p>',
        text: req.text ? 'Hello Oak' : 'Hello {{ name }}',
        text_source: req.text ? 'custom' : 'auto',
      },
    })
  })
  await page.goto('/console/workspace/test-workspace/templates')
  await page.getByRole('button', { name: 'Create Template', exact: true }).click()
  await page.getByRole('tab', { name: /2. Template/ }).click()
  const button = page.getByRole('button', { name: 'Text version' })
  await button.click()
  const modal = page.getByRole('dialog', { name: 'Text version' })
  await modal.getByRole('button', { name: 'Start from automatic text' }).click()
  const field = modal.getByRole('textbox', { name: 'Text version' })
  await expect(field).toHaveValue('Hello {{ name }}')
  await field.fill('Hi {{ name }}')
  await modal.getByRole('button', { name: 'Preview', exact: true }).click()
  await expect(modal.getByText('Hello Oak')).toBeVisible()
  await page.screenshot({ path: info.outputPath('text.png'), animations: 'disabled' })
  await modal.getByRole('button', { name: 'Done' }).click()
  await button.click()
  await expect(field).toHaveValue('Hi {{ name }}')
})
