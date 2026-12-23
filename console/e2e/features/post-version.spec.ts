import { test, expect } from '../fixtures/auth'
import { mockBlogPosts } from '../fixtures/mock-data'
test('an unpinned blog post opens the latest template and stays unpinned on save', async ({
  authenticatedPageWithData: page,
}, info) => {
  const base = mockBlogPosts[0]
  const post = {
    ...base,
    settings: {
      ...base.settings,
      featured_image_url: '',
      template: { template_id: 'tpl-1', template_version: 0 },
    },
  }
  let version = 7
  let saved: number | undefined
  let updateBase: number | undefined
  const current = () => ({
    template: {
      id: 'tpl-1',
      channel: 'web',
      version,
      web: {
        content: {
          type: 'doc',
          content: [{ type: 'paragraph', content: [{ type: 'text', text: 'Latest web post' }] }],
        },
      },
    },
  })
  await page.route('**/api/blogPosts.list*', (route) =>
    route.fulfill({ json: { total_count: 1, posts: [post] } }),
  )
  await page.route('**/api/templates.get*', (route) => route.fulfill({ json: current() }))
  await page.route('**/api/templates.update*', (route) => {
    updateBase = route.request().postDataJSON().base_version
    version++
    return route.fulfill({ json: current() })
  })
  await page.route('**/api/blogPosts.update*', (route) => {
    saved = route.request().postDataJSON().template_version
    return route.fulfill({ json: { post } })
  })
  await page.goto('/console/workspace/test-workspace/blog')
  await page
    .locator('tr')
    .filter({ hasText: post.settings.title })
    .locator('[data-icon="pen-to-square"]')
    .first()
    .click()
  await expect(page.getByText('Latest web post', { exact: true }).first()).toBeVisible()
  await page.getByPlaceholder('Post title', { exact: true }).fill('The updated title')
  expect(
    await page.locator('[data-editor-container]').evaluate((node) => node.clientWidth),
  ).toBeGreaterThan(300)
  await page.screenshot({ path: info.outputPath('unpinned.png'), animations: 'disabled' })
  await page.getByRole('button', { name: 'Save', exact: true }).last().click()
  await expect.poll(() => saved).toBe(0)
  expect(updateBase).toBe(7)
})
