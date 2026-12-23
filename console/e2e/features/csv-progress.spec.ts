import { test, expect } from '../fixtures/auth'
test('CSV stops after cancellation, resumes at the acknowledged row and reports original row numbers', async ({
  authenticatedPageWithData: page,
}, info) => {
  let release!: () => void
  const gate = new Promise<void>((r) => {
    release = r
  })
  const batches: number[] = []
  await page.route('**/api/contacts.import', async (route) => {
    const contacts = route.request().postDataJSON().contacts
    const index = batches.push(contacts.length)
    if (index === 2) await gate
    const operations = contacts
      .map(({ email }: { email: string }, i: number) =>
        email === 'user205@example.org'
          ? { action: 'error', input_index: i, email, error: 'Rejected row' }
          : { email, action: 'create' },
      )
      .reverse()
    await route.fulfill({ json: { operations } })
  })
  await page.goto('/console/workspace/test-workspace/contacts')
  await page.getByRole('button', { name: 'CSV', exact: true }).hover()
  await page.getByText('Import', { exact: true }).first().click()
  const drawer = page.getByRole('dialog', { name: 'Import Contacts from CSV' })
  const rows = Array.from({ length: 205 }, (_, i) => 'user' + (i + 1) + '@example.org')
  await drawer
    .locator('input[type=file]')
    .setInputFiles({
      name: 'contacts.csv',
      mimeType: 'text/csv',
      buffer: Buffer.from('email\n' + rows.join('\n') + '\n'),
    })
  await drawer.getByText('Start Upload', { exact: true }).click()
  await expect.poll(() => batches.length).toBe(2)
  await drawer.getByText('Cancel', { exact: true }).click()
  release()
  await expect(drawer.getByText('Resume Upload', { exact: true })).toBeVisible()
  expect(
    await page.evaluate(
      () =>
        JSON.parse(localStorage.getItem('csv_upload_progress_test-workspace_contacts.csv')!)
          .currentRow,
    ),
  ).toBe(100)
  await drawer.getByText('Resume Upload', { exact: true }).click()
  const row = drawer.locator('tr').filter({ hasText: 'Rejected row' })
  await expect(row.locator('td').first()).toHaveText('206')
  expect(batches).toEqual([100, 100, 100, 5])
  await page.screenshot({ path: info.outputPath('csv.png'), animations: 'disabled' })
})
