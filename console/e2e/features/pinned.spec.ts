import { test, expect } from '../fixtures/auth'
test('the sidebar overlays contacts until pinned', async ({
  authenticatedPageWithData: page,
}, info) => {
  test.skip(info.project.name === 'mobile')
  await page.goto('/console/workspace/test-workspace/contacts')
  const rail = page.locator('.workspace-sider')
  await expect(rail).toHaveCSS('width', '80px')
  await rail.hover()
  await expect(rail).toHaveCSS('width', '250px')
  await expect(
    page
      .locator('.ant-layout')
      .filter({ has: page.locator('main') })
      .last(),
  ).toHaveCSS('margin-left', '80px')
  await page.getByRole('button', { name: 'Pin sidebar', exact: true }).click()
  await page.mouse.move(800, 440)
  await page.reload()
  await expect(rail).toHaveCSS('width', '250px')
  await expect(page.getByRole('button', { name: 'Unpin sidebar' })).toBeVisible()
  await page.screenshot({ path: info.outputPath('pinned.png') })
})
