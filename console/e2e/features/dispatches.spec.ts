import { test, expect } from '../fixtures/auth'
test('transactional reports, examples and filtered logs', async ({
  authenticatedPageWithData: page,
}, info) => {
  await page.route('**/api/analytics.query**', (route) => {
    const { query } = route.request().postDataJSON()
    return route.fulfill({
      json: {
        data: query.timeDimensions
          ? [{ sent_at_day: new Date().toISOString(), count_sent: 12 }]
          : [
              {
                transactional_notification_id: 'transactional-1',
                count_sent: 14,
                count_tracked_opens: 10,
                count_opened: 3,
                count_tracked_clicks: 5,
                count_clicked: 1,
                last_sent_at: '2025-01-03T10:00:00Z',
              },
            ],
      },
    })
  })
  await page.route('**/api/messages.list**', (route) =>
    route.fulfill({
      json: {
        messages:
          new URL(route.request().url()).searchParams.get('transactional_notification_id') ===
          'transactional-1'
            ? [
                {
                  id: 'example',
                  sent_at: '2025-01-03T10:00:00Z',
                  contact_email: 'test@example.net',
                },
              ]
            : [],
      },
    }),
  )
  await page.goto('/console/workspace/test-workspace/transactional-notifications')
  await expect(page.getByText('30%', { exact: true })).toBeVisible()
  await expect(page.getByText('20%', { exact: true })).toBeVisible()
  await page.getByRole('link', { name: 'Password Reset' }).click()
  await expect(page).toHaveURL(/detail=transactional-1/)
  await page.reload()
  const panel = page.getByRole('dialog', { name: 'Password Reset' })
  await expect(
    panel
      .getByRole('table', { name: 'Sends per day' })
      .getByRole('cell', { name: '12', exact: true }),
  ).toHaveCount(1)
  await expect(panel.getByText('test@example.net')).toBeVisible()
  await expect(panel.getByRole('link', { name: 'Message History' })).toHaveAttribute(
    'href',
    /transactional_notification_id=transactional-1/,
  )
  await page.screenshot({ path: info.outputPath('dispatch.png'), animations: 'disabled' })
  await panel.getByRole('button', { name: 'API Command' }).click()
  for (const name of ['Python', 'TypeScript', 'cURL'])
    await page.getByRole('tab', { name, exact: true }).click()
})
