import { test, expect } from '../fixtures/auth'
test('subject search, reference check, linked preview and a fresh import', async ({
  authenticatedPageWithData: page,
}, info) => {
  await page.route('**/api/templates.usage**', (route) =>
    route.fulfill({
      json: {
        usage: { 'tpl-1': { broadcasts: 1 } },
        references: [{ id: 'one', type: 'broadcast', name: 'Monthly news' }],
        hidden_types: [],
      },
    }),
  )
  await page.goto('/console/workspace/test-workspace/templates')
  await page.getByPlaceholder('Search by name or subject').fill('Welcome to')
  const row = page.locator('.ant-table-row').filter({ hasText: 'Welcome Email' })
  await expect(row.getByText('Broadcasts · 1')).toBeVisible()
  await row.getByRole('button', { name: 'Delete Template' }).click()
  await expect(page.getByText(/Monthly news/)).toBeVisible()
  await page.getByRole('button', { name: 'Cancel', exact: true }).click()
  await row.getByRole('button', { name: 'Preview Template' }).click()
  await expect(page).toHaveURL(/preview=tpl-1/)
  await page.reload()
  await expect(page.getByRole('dialog', { name: 'Welcome Email' })).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(page).not.toHaveURL(/preview=/)
  await page.screenshot({ path: info.outputPath('directory.png'), animations: 'disabled' })
  await page
    .locator('input[accept*=".mjml"]')
    .first()
    .setInputFiles({
      name: 'notice.mjml',
      mimeType: 'text/xml',
      buffer: Buffer.from(
        '<mjml><mj-body><mj-section><mj-column><mj-text>Imported heading</mj-text></mj-column></mj-section></mj-body></mjml>',
      ),
    })
  const drawer = page.getByRole('dialog', { name: 'Create an email template' })
  await expect(drawer).toBeVisible()
  await drawer.getByRole('tab', { name: /2. Template/ }).click()
  await expect(drawer.getByText('Imported heading', { exact: true }).first()).toBeVisible()
})
