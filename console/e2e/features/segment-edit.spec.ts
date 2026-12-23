import { test, expect } from '../fixtures/auth'
test('segment validation and keeping unfinished changes', async ({
  authenticatedPageWithData: page,
}, info) => {
  await page.goto('/console/workspace/test-workspace/contacts')
  await page.getByRole('button', { name: 'Segment', exact: true }).click()
  const drawer = page.getByRole('dialog', { name: 'New segment' })
  const input = drawer.locator('input[id$="_name"]')
  await input.fill('!!!')
  await drawer.getByText('Confirm', { exact: true }).click()
  await expect(
    drawer.getByText('Include a Latin letter or digit in the name.').first(),
  ).toBeVisible()
  await input.fill('New readers')
  await drawer.getByText('Confirm', { exact: true }).click()
  await expect(drawer.getByText('At least one condition is required').first()).toBeVisible()
  await drawer.getByText('Cancel', { exact: true }).click()
  await page.getByText('Keep editing', { exact: true }).click()
  await expect(input).toHaveValue('New readers')
  await expect(page.getByText('Keep editing', { exact: true })).toBeHidden()
  await page.screenshot({ path: info.outputPath('segment.png'), animations: 'disabled' })
  await drawer.getByText('Cancel', { exact: true }).click()
  await page.getByRole('button', { name: 'Discard changes' }).click()
  await expect(drawer).toBeHidden()
})
