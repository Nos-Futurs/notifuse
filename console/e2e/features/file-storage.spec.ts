import { test, expect } from '../fixtures/auth'
import { mockUserMeResponse, mockWorkspace } from '../fixtures/mock-data'

test('uses the workspace API and uploads a file directly with a signed URL', async ({
  authenticatedPageWithData: page,
}, info) => {
  const file_manager = {
    endpoint: 'https://assets.invalid',
    bucket: 'images',
    access_key: 'key-id',
    has_secret_key: true,
  }
  const workspace = { ...mockWorkspace, settings: { ...mockWorkspace.settings, file_manager } }
  await page.route('**/api/user.me*', (route) =>
    route.fulfill({ json: { ...mockUserMeResponse, workspaces: [workspace] } }),
  )
  const keys = ['notes.txt', 'archives/previous.txt', 'archives/April/portrait.png']
  const uploaded: string[] = []
  await page.route('**/api/files.list*', (route) =>
    route.fulfill({
      json: {
        objects: keys.map((key) => ({ key, size: 27, last_modified: '2026-04-04T11:00:00Z' })),
      },
    }),
  )
  await page.route('**/api/files.presignUpload', (route) => {
    const body = route.request().postDataJSON()
    expect(body).toMatchObject({ key: 'new.txt', workspace_id: workspace.id, size: 5 })
    return route.fulfill({
      json: {
        url: 'https://assets.invalid/images/new.txt?signature=temporary',
        headers: { 'Content-Type': 'text/plain' },
      },
    })
  })
  await page.route('https://assets.invalid/**', (route) => {
    if (route.request().url().endsWith('portrait.png'))
      return route.fulfill({
        contentType: 'image/svg+xml',
        body: '<svg xmlns="http://www.w3.org/2000/svg" width="72" height="48"><rect width="72" height="48" fill="#287569"/></svg>',
      })
    const request = route.request()
    if (request.method() === 'PUT') {
      expect(request.headers().authorization).toBeUndefined()
      expect(request.headers().cookie).toBeUndefined()
      uploaded.push(request.postData()!)
      keys.push('new.txt')
    }
    return route.fulfill({
      status: 200,
      body: '',
      headers: {
        'access-control-allow-origin': '*',
        'access-control-allow-methods': 'PUT',
        'access-control-allow-headers': '*',
      },
    })
  })
  await page.route('**/api/files.delete', (route) => {
    expect(route.request().postDataJSON().keys).toEqual(['new.txt'])
    keys.pop()
    return route.fulfill({ json: { deleted: 1, failed: 0 } })
  })
  await page.goto('/console/workspace/test-workspace/file-manager')
  await expect(page.getByText('notes.txt', { exact: true })).toBeVisible()
  await expect(page.getByText('archives', { exact: true })).toBeVisible()
  await page
    .locator('input[type=file]')
    .first()
    .setInputFiles({ name: 'new.txt', mimeType: 'text/plain', buffer: Buffer.from('hello') })
  await expect.poll(() => uploaded).toEqual(['hello'])
  await expect(page.getByText('new.txt', { exact: true })).toBeVisible()
  await page.screenshot({ path: info.outputPath('files.png') })
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true)
  await page
    .getByRole('row')
    .filter({ hasText: 'new.txt' })
    .getByRole('button', { name: 'Delete', exact: true })
    .click()
  await page.locator('.ant-popconfirm').getByRole('button', { name: 'Delete', exact: true }).click()
  await expect(page.getByText('new.txt', { exact: true })).toHaveCount(0)
  await page.getByPlaceholder('Search files').fill('portrait')
  await page.getByText('Grid', { exact: true }).click()
  await page.getByRole('button', { name: /portrait.png/ }).click()
  await expect(page).toHaveURL(/file=archives/)
  await page.reload()
  const aside = page.getByRole('complementary', { name: 'Preview' })
  await expect(aside.getByText('72 × 48')).toBeVisible()
  await page.screenshot({ path: info.outputPath('storage.png'), animations: 'disabled' })
  await aside.getByRole('button', { name: 'Close' }).click()
  if (info.project.name === 'mobile') await page.getByText('Folders', { exact: true }).click()
  await page.getByText('archives · 2').click()
  await expect(page.getByText('previous.txt', { exact: true })).toBeVisible()
})
