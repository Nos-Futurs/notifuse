import { test, expect } from '../fixtures/auth'
test('failed save stays open, then a new saved block can be inserted and undone', async ({
  authenticatedPage: page,
}, info) => {
  let attempts = 0
  await page.route('**/api/templateBlocks.create', (route) => {
    const { name, block } = route.request().postDataJSON()
    return ++attempts === 1
      ? route.fulfill({ status: 400, json: { error: 'Save refused' } })
      : route.fulfill({ json: { block: { id: 'saved' + attempts, name, block } } })
  })
  page.on('pageerror', (err) => console.log('Script error', err.message))
  await page.goto('/console/workspace/test-workspace/templates')
  await page.getByRole('button', { name: 'Create Template', exact: true }).click()
  await page.getByRole('button', { name: 'Template gallery' }).click()
  await page.getByRole('button', { name: 'Your verification code' }).click()
  await page.getByRole('tab', { name: /2. Template/ }).click()
  const canvas = page.locator('[data-email-canvas]').first()
  const code = canvas.getByText('{{ code }}', { exact: true })
  await code.first().click()
  await page.getByRole('button', { name: 'Save Block', exact: true }).first().click()
  const modal = page.getByRole('dialog', { name: 'Save Block' })
  await modal.getByPlaceholder('Enter a name for this block').fill('Challenge code')
  await modal.getByRole('button', { name: 'Save', exact: true }).click()
  await expect(page.getByText('Save refused').first()).toBeVisible()
  await expect(modal).toBeVisible()
  await expect(modal.locator('.ant-btn-loading')).toHaveCount(0)
  await modal.getByRole('button', { name: 'Save', exact: true }).click()
  await expect(modal).toBeHidden()
  const item = page.locator('.saved-tile').filter({ hasText: 'Challenge code' })
  await expect(item).toBeVisible()
  await page.screenshot({ path: info.outputPath('library.png'), animations: 'disabled' })
  const before = await canvas.locator('[data-block-id]').count()
  await item.getByRole('button', { name: 'Insert' }).click()
  await expect(canvas.locator('[data-block-id]')).toHaveCount(before + 1)
  await page.locator('.ant-message').getByText('Undo', { exact: true }).click()
  await expect(canvas.locator('[data-block-id]')).toHaveCount(before)
  expect(attempts).toBe(2)
  await page.route('**/api/templateBlocks.update', (route) =>
    route.fulfill({ json: { block: route.request().postDataJSON() } }),
  )
  await page.route('**/api/templateBlocks.delete', (route) =>
    route.fulfill({ json: { success: true } }),
  )
  if (info.project.name === 'mobile')
    await page.locator('.editor-panes').getByText('Blocks', { exact: true }).click()
  const search = page.locator('.block-library input').first()
  await search.fill('other')
  await expect(item).toHaveCount(0)
  await search.fill('challenge')
  const manage = async (name: string, action: string, value?: string) => {
    await page.getByRole('button', { name: name + ' …', exact: true }).click()
    await page
      .locator('.ant-dropdown:not(.ant-dropdown-hidden)')
      .getByRole('menuitem', { name: action, exact: true })
      .click()
    const editor = page.getByRole('dialog', { name: action, exact: true })
    if (value) await editor.locator('input').fill(value)
    await editor.locator('.ant-modal-footer .ant-btn-primary').click()
    await expect(editor).toBeHidden()
    await expect(page.getByRole('menuitem', { name: action, exact: true })).toHaveCount(0)
  }
  await manage('Challenge code', 'Rename', 'Passcode')
  await manage('Passcode', 'Duplicate', 'Temporary')
  await expect(page.locator('.saved-tile')).toHaveCount(2)
  await manage('Temporary', 'Delete')
  await expect(page.locator('.saved-tile')).toHaveCount(1)
  if (info.project.name === 'desktop') {
    await page
      .locator('.basic-tile')
      .filter({ hasText: /^Divider$/ })
      .dragTo(code.first())
    await expect(canvas.locator('[data-block-id]')).toHaveCount(before + 1)
  }
})
