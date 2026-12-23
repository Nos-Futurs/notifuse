import { test, expect } from '../fixtures/auth'
test('pause workspace access and revoke a connection', async ({
  authenticatedPageWithData: page,
}, info) => {
  let disabled = false
  let grants = [
    {
      id: 'one',
      client_name: 'claude.ai',
      api_key_name: 'Reports',
      created_at: '2026-10-12T00:00:00Z',
    },
  ]
  await page.route('**/api/workspaces.getMCPSettings*', (r) =>
    r.fulfill({ json: { disabled, available: true } }),
  )
  await page.route('**/api/workspaces.setMCPSettings', (r) => {
    disabled = r.request().postDataJSON().disabled
    return r.fulfill({ json: { disabled } })
  })
  await page.route('**/api/oauth.listWorkspaceGrants*', (r) => r.fulfill({ json: { grants } }))
  await page.route('**/api/oauth.revokeGrant', (r) => {
    expect(r.request().postDataJSON()).toEqual({ workspace_id: 'test-workspace', grant_id: 'one' })
    grants = []
    return r.fulfill({ json: { success: true } })
  })
  await page.goto('/console/workspace/test-workspace/settings/mcp')
  await expect(page.getByText('claude.ai')).toBeVisible()
  await expect(page.getByText('test-workspace', { exact: true })).toBeVisible()
  const toggle = page.getByRole('switch', { name: 'MCP' })
  await expect(toggle).toBeChecked()
  await page.screenshot({ path: info.outputPath('clients.png'), animations: 'disabled' })
  await toggle.click()
  await expect(toggle).not.toBeChecked()
  await page.getByRole('button', { name: 'Disconnect' }).click()
  await page.getByRole('button', { name: 'Disconnect' }).last().click()
  await expect(page.getByText('No connected apps')).toBeVisible()
})
