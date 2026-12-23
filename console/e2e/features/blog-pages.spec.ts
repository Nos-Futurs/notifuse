import { test, expect } from '../fixtures/auth'
import { mockBlogPostsResponse } from '../fixtures/mock-data'
test('blog pages beyond 100 and title search',async ({authenticatedPageWithData:page},info)=>{
  await page.route('**/api/blogPosts.list*',route=>{
    const params=new URL(route.request().url()).searchParams
    const base=mockBlogPostsResponse.posts[0]
    const title=params.get('search') || 'Page '+(1+Number(params.get('offset'))/50)
    return route.fulfill({json:{total_count:101,posts:[{...base,settings:{...base.settings,title}}]}})
  })
  await page.goto('/console/workspace/test-workspace/blog')
  await expect(page.getByText('Page 1',{exact:true})).toBeVisible()
  await page.locator('.ant-pagination-item-3').click()
  await expect(page.getByText('Page 3',{exact:true})).toBeVisible()
  await page.getByPlaceholder('Search',{exact:true}).fill('Moss & trees')
  await expect(page.getByText('Moss & trees',{exact:true})).toBeVisible()
  await expect(page.locator('.ant-pagination-item-active')).toHaveText('1')
  await page.getByText('Scheduled',{exact:true}).first().click()
  await expect(page).toHaveURL(/status=scheduled/)
  await expect(page.getByText('Moss & trees',{exact:true})).toBeVisible()
  await page.screenshot({path:info.outputPath('posts.png'),animations:'disabled'})
})
