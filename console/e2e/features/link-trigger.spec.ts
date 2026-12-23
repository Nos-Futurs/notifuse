import { test, expect } from '../fixtures/auth'

test('edits the saved link trigger filters', async ({ authenticatedPageWithData: page }) => {
  const flow = {
    id: 'flow1', name: 'Signup', status: 'draft', root_node_id: 'start',
    trigger: { event_kind: 'email.link_clicked', frequency: 'once', link_url: '/books/',
      broadcast_id: 'spring', template_id: 'book-sale' },
    nodes: [{ id: 'start', type: 'trigger', config: {}, position: { x: 0, y: 0 } }]
  }
  await page.route('**/api/automations.list**', route =>
    route.fulfill({ json: { automations: [flow], total: 1 } }))
  await page.goto('/console/workspace/test-workspace/automations')
  await page.getByRole('button', { name: 'Edit Automation' }).click()
  await page.locator('.react-flow__node[data-id="start"]').click()
  await expect(page.locator('input[value="/books/"]')).toBeVisible()
  await expect(page.locator('input[value="spring"]')).toHaveAttribute('maxlength', '64')
  await expect(page.locator('input[value="book-sale"]')).toHaveAttribute('maxlength', '64')
})
