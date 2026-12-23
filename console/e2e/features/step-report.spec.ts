import { test, expect } from '../fixtures/auth'

test('inflight only counts journeys currently on the step', async ({
  authenticatedPageWithData: page
}) => {
  const flow = {
    id: 'flow1', name: 'Signup', status: 'live', root_node_id: 'start',
    trigger: { event_kind: 'contact.created', frequency: 'once' },
    stats: { enrolled: 800, completed: 791, exited: 0, failed: 0 },
    nodes: [
      { id: 'start', type: 'trigger', config: {}, next_node_id: 'hold', position: { x: 0, y: 0 } },
      { id: 'hold', type: 'delay', config: { duration: 1, unit: 'hours' }, position: { x: 0, y: 200 } }
    ]
  }
  await page.route('**/api/automations.list**', route =>
    route.fulfill({ json: { automations: [flow], total: 1 } }))
  await page.route('**/api/automations.nodeStats**', route =>
    route.fulfill({ json: { automation_id: 'flow1', nodes: {
      hold: { node_type: 'delay', visits: 800, completed: 791, in_progress: 2, waiting: 6,
        retrying: 1, failed_attempts: 0, skipped: 0 }
    } } }))
  await page.goto('/console/workspace/test-workspace/automations')
  await page.getByRole('button', { name: 'View Flow Stats' }).click()
  const step = page.locator('.react-flow__node[data-id="hold"]')
  await expect(step.getByText('9', { exact: true })).toBeVisible()
  await expect(step.getByText('791', { exact: true })).toBeVisible()
})
