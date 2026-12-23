import { test, expect } from '../fixtures/auth'
test('a reserved list ID keeps the entered name and explains the refusal', async ({
  authenticatedPageWithData: page,
}, info) => {
  await page.route('**/api/lists.get**', (route) =>
    route.fulfill({ json: { list: { id: 'readers' } } }),
  )
  await page.route('**/api/lists.create', (route) =>
    route.fulfill({ status: 400, json: { code: 'list_id_deleted', error: 'Deleted' } }),
  )
  await page.goto('/console/workspace/test-workspace/lists')
  await page.getByRole('button', { name: 'Create List' }).first().click()
  const drawer = page.getByRole('dialog', { name: 'Create New List' })
  const name = drawer.getByPlaceholder('Enter list name')
  await name.fill('Readers')
  await expect(drawer.getByText('Another list already uses this ID.')).toBeVisible()
  await drawer.getByPlaceholder('Enter a unique alphanumeric ID').fill('retired')
  await drawer.getByRole('button', { name: 'Create', exact: true }).click()
  await expect(drawer.getByText('This ID is reserved by a deleted list.')).toBeVisible()
  await expect(name).toHaveValue('Readers')
  await page.screenshot({ path: info.outputPath('list.png'), animations: 'disabled' })
})
