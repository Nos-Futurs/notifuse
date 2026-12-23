import { test, expect } from '../fixtures/auth'
test('dashboard breaks down daily sends and upcoming broadcasts', async ({
  authenticatedPageWithData: page
}, info) => {
  await page.route('**/api/analytics.query**', (route) => {
    const { query: q } = route.request().postDataJSON()
    const day = q.timeDimensions?.[0]?.dateRange?.[0]
    const data =
      q.schema === 'web_sessions'
        ? [{ sessions: 375 }]
        : q.dimensions?.includes('origin')
          ? [
              { sent_at_day: day, origin: 'automation', count_sent: 29 },
              { sent_at_day: day, origin: 'transactional', count_sent: 13 }
            ]
          : [
              {
                count_sent: 100,
                count_tracked_opens: 90,
                count_opened: 45,
                count_tracked_clicks: 80,
                count_clicked: 8,
                count_delivered: 87
              }
            ]
    return route.fulfill({ json: { data } })
  })
  await page.route('**/api/broadcasts.list**', (r) =>
    r.fulfill({
      json: {
        broadcasts: [
          {
            name: 'Annual meeting',
            id: 'notice',
            status: 'scheduled',
            schedule: { scheduled_date: '2027-01-03', scheduled_time: '10:00' }
          }
        ]
      }
    })
  )
  await page.goto('/console/workspace/test-workspace/')
  await expect(page.getByText('Annual meeting')).toBeVisible()
  await expect(page.getByText('375', { exact: true })).toBeVisible()
  const table = page.getByRole('table', { name: 'Sends per day' })
  await expect(table.getByRole('row')).toHaveCount(15)
  await expect(table.getByRole('cell', { name: '29', exact: true })).toHaveCount(1)
  await page.screenshot({ path: info.outputPath('overview.png'), animations: 'disabled' })
})

test('empty dashboard explains the next steps before a first send', async ({
  authenticatedPageWithData: page
}, info) => {
  await page.route('**/api/analytics.query**', (route) =>
    route.fulfill({
      json: { data: [{ count: 0, count_sent: 0, sessions: 0, last_sent_at: null }] }
    })
  )
  await page.route('**/api/broadcasts.list**', (r) => r.fulfill({ json: { broadcasts: [] } }))
  await page.route('**/api/messages.list**', (r) => r.fulfill({ json: { messages: [] } }))
  await page.goto('/console/workspace/test-workspace/')
  await expect(page.getByRole('link', { name: /Send your first email/ })).toBeVisible()
  await expect(page.getByText('Site visits will appear here.')).toBeVisible()
  await expect(page.getByText('Failed deliveries will appear here.')).toBeVisible()
  await expect(page.getByText('Email Metrics', { exact: true })).toHaveCount(0)
  await page.screenshot({ path: info.outputPath('getting-started.png'), animations: 'disabled' })
})
