import { test, expect } from '../fixtures/auth'
import { mockContacts } from '../fixtures/mock-data'
test('contact link, previous and next, edit cancellation and refresh', async ({
  authenticatedPageWithData: page,
}, info) => {
  await page.route('**/api/contacts.list*', (route) => {
    const target = new URL(route.request().url()).searchParams.get('exact_email')
    return route.fulfill({
      json: {
        contacts: target ? mockContacts.filter((row) => row.email === target) : mockContacts,
      },
    })
  })
  await page.route('**/api/timeline.list*', (r) => r.fulfill({ json: { entries: [] } }))
  await page.goto('/console/workspace/test-workspace/contacts')
  await page.getByRole('link', { name: 'john@example.com', exact: true }).click()
  const drawer = page.getByRole('dialog', { name: 'Contact Details' })
  await expect(drawer.getByText('john@example.com', { exact: true })).toBeVisible()
  await drawer.getByText('John', { exact: true }).first().click()
  const field = drawer.locator('.contact-details input').first()
  await field.fill('Temporary')
  await field.press('j')
  await field.press('Escape')
  await expect(field).toBeHidden()
  await expect(drawer.getByText('John', { exact: true }).first()).toBeVisible()
  await page.keyboard.press('j')
  await expect(drawer.getByText('Jane', { exact: true }).first()).toBeVisible()
  await expect(page).toHaveURL(/contact=jane/)
  await page.reload()
  await expect(drawer.getByText('Jane', { exact: true }).first()).toBeVisible()
  await page.screenshot({ path: info.outputPath('contact.png'), animations: 'disabled' })
  await page.keyboard.press('k')
  await expect(drawer.getByText('John', { exact: true }).first()).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(drawer).toBeHidden()
  await expect(page).not.toHaveURL(/contact=/)
})
