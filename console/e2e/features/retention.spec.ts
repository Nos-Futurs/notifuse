import { test, expect } from '../fixtures/auth'
test('preview before scheduling retention', async ({ authenticatedPageWithData: page }, info) => {
  let saved = false
  const policy = { categories: { message_history: 90 } }
  await page.route('**/api/dataRetention.*', (r) => {
    const op = r.request().url().split('dataRetention.')[1].split('?')[0]
    if (op === 'get')
      return r.fulfill({
        json: {
          categories: [
            {
              category: 'message_history',
              suggested_days: 365,
              min_days: 90,
              default_days: 0,
            },
            {
              category: 'inactive_contacts',
              suggested_days: 1095,
              min_days: 180,
              default_days: 0,
            },
          ],
          policy: { categories: {} },
          defaults: { message_history: 0, inactive_contacts: 0 },
          pending: saved ? { policy, effective_at: '2027-01-15T00:00:00Z' } : undefined,
        },
      })
    expect(r.request().postDataJSON().policy).toEqual(policy)
    if (op === 'preview')
      return r.fulfill({
        json: {
          pending: true,
          categories: { message_history: { affected: 23 } },
        },
      })
    saved = true
    return r.fulfill({ json: {} })
  })
  await page.goto('/console/workspace/test-workspace/settings/retention')
  await page.getByRole('combobox', { name: 'Message history' }).click()
  await page.getByText('Limit in days', { exact: true }).last().click()
  const field = page.getByRole('spinbutton', { name: 'Message history Days' })
  await field.fill('90')
  await field.press('Enter')
  await page.screenshot({
    path: info.outputPath('retention.png'),
    animations: 'disabled',
  })
  await page.getByRole('button', { name: 'Review retention' }).click()
  await expect(page.getByRole('dialog')).toContainText('23')
  expect(saved).toBeFalsy()
  await page.getByRole('button', { name: 'Save retention policy' }).click()
  await expect(page.getByText('Cancel pending change')).toBeVisible()
})

test('segment contacts approaching deletion', async ({ authenticatedPageWithData: page }) => {
  await page.goto('/console/workspace/test-workspace/contacts')
  await page.getByRole('button', { name: 'Segment', exact: true }).click()
  await page.getByRole('button', { name: 'Condition', exact: true }).click()
  await page.locator('.ant-cascader-menu-item').filter({ hasText: 'Data retention' }).click()
  const field = page.getByRole('spinbutton', { name: 'Days', exact: true })
  await expect(field).toHaveValue('30')
  await field.fill('12')
  await field.blur()
  await expect(field).toHaveValue('12')
})
