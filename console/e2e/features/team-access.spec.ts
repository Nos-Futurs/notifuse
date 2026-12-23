import { test, expect } from '../fixtures/auth'
test('invitation expiration and fork source are accessible', async ({
  authenticatedPageWithData: page
}, info) => {
  await page.route('**/api/workspaces.members*', (r) =>
    r.fulfill({
      json: {
        members: [
          {
            type: 'user',
            user_id: 'pending',
            role: 'member',
            email: 'invited@example.org',
            invitation_expires_at: '2027-01-14T09:30:00Z'
          }
        ]
      }
    })
  )
  await page.goto('/console/workspace/test-workspace/settings/team')
  await expect(page.locator('time[datetime^="2027-01-14"]')).toBeVisible()
  await expect(page.getByText('Invalid Date')).toHaveCount(0)
  await page.getByRole('button', { name: 'test@example.com' }).click()
  await expect(page.getByRole('link', { name: /Source code/ })).toHaveAttribute(
    'href',
    'https://github.com/Nos-Futurs/notifuse/tree/codex/notifuse-agpl'
  )
  await page.screenshot({ path: info.outputPath('team.png'), animations: 'disabled' })
})
