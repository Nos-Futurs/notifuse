import { test, expect } from '../fixtures/auth'
test('instance identity replaces default navigation', async ({authenticatedPageWithData: page},info) => {
  await page.route('**/config.js*',r=>r.fulfill({contentType:'application/javascript',body:`
    window.API_ENDPOINT='https://localapi.notifuse.com:4000'
    window.ROOT_EMAIL='test@example.com'
    window.IS_INSTALLED=true
    window.INSTANCE_BRANDING={branding_name:'Field Notes',branding_hide_help_menu:true}
  `}))
  await page.goto('/console/workspace/test-workspace/broadcasts')
  await expect(page.getByRole('button',{name:'test@example.com'})).toBeVisible()
  await expect(page).toHaveTitle('Console | Field Notes')
  await expect(page.getByRole('button',{name:'Help'})).toHaveCount(0)
  if(info.project.name==='desktop')await expect(page.getByText('Field Notes',{exact:true})).toBeVisible()
  await page.screenshot({path:info.outputPath('brand.png'),animations:'disabled'})
})
