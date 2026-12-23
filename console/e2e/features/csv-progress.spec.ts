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
  await drawer.locator('input[type=file]').setInputFiles({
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
  await expect(drawer.getByText(/Created · 204/)).toBeVisible()
  const download = page.waitForEvent('download')
  await drawer.getByRole('button', { name: /Download failed rows/ }).click()
  const file = await download
  const { readFile } = await import('node:fs/promises')
  expect((await readFile(await file.path(), 'utf8')).trim().split(/\r?\n/)).toEqual([
    'email',
    'user205@example.org',
  ])
  expect(batches).toEqual([100, 100, 100, 5])
  await page.screenshot({ path: info.outputPath('csv.png'), animations: 'disabled' })
})

test('pick column, count duplicates and retry only failures', async ({
  authenticatedPageWithData: page,
}) => {
  const requests: string[] = []
  await page.route('**/api/contacts.delete', (route) => {
    const email = route.request().postDataJSON().email
    requests.push(email)
    return requests.length === 1
      ? route.fulfill({ status: 400, json: { error: 'Unavailable' } })
      : route.fulfill({ json: { success: true } })
  })
  await page.goto('/console/workspace/test-workspace/contacts')
  await page.getByRole('button', { name: 'Bulk Update', exact: true }).click()
  const drawer = page.getByRole('dialog', { name: 'Bulk Update Contacts' })
  await drawer.getByText('Delete contacts', { exact: true }).click()
  await drawer.locator('input[type=file]').setInputFiles({
    name: 'pick.csv',
    mimeType: 'text/csv',
    buffer: Buffer.from(
      'name,address\nA,a@example.org\nB,b@example.org\nC,A@example.org\nD,invalid',
    ),
  })
  await drawer.getByRole('combobox', { name: 'Email column' }).click()
  await page.locator('.ant-select-item-option').filter({ hasText: 'address' }).click()
  await expect(drawer.getByText(/Duplicates · 1.*Invalid · 1/)).toBeVisible()
  await drawer.getByRole('button', { name: 'DELETE', exact: true }).click()
  await drawer.getByRole('button', { name: /Retry failed/ }).click()
  await expect.poll(() => requests).toEqual(['a@example.org', 'b@example.org', 'a@example.org'])
  await expect(drawer.getByRole('button', { name: /Retry failed/ })).toHaveCount(0)
})
