import { test, expect } from '../fixtures/auth'
test('a pending invitation joins the selected workspace', async ({
  authenticatedPageWithData: page
}, info) => {
  await page.route('**/api/workspaces.pendingInvitations', (r) =>
    r.fulfill({
      json: {
        invitations: [{ id: 'one', workspace_name: 'Orchard', workspace_id: 'test-workspace' }]
      }
    })
  )
  await page.route('**/api/workspaces.joinInvitation', (r) => {
    expect(r.request().postDataJSON()).toEqual({ invitation_id: 'one' })
    return r.fulfill({ json: { workspace_id: 'test-workspace' } })
  })
  await page.goto('/console/')
  await expect(page.getByText('Orchard')).toBeVisible()
  await page.screenshot({ path: info.outputPath('pending.png') })
  await page.getByRole('button', { name: 'Join', exact: true }).click()
  await expect(page).toHaveURL(/workspace\/test-workspace/)
})
