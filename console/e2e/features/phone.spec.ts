import { test, expect } from '../fixtures/auth'
test.use({fullConsole:false})
test('phone starts read only and can switch to the full console', async ({
  authenticatedPageWithData: page
}, info) => {
  await page.setViewportSize({ width: 390, height: 844 })

  await page.goto('/console/workspace/test-workspace/broadcasts')
  await expect(page.getByText('Read only')).toBeVisible()
  await expect(page.getByText('January Newsletter')).toBeVisible()
  await expect(
    page.getByRole('button', { name: 'Delete Broadcast' })
  ).toHaveCount(0)
  await page.screenshot({ path: info.outputPath('phone.png') })
  await page.getByRole('button', { name: 'More options' }).click()
  await page.getByText('Open full console').click()
  await expect(
    page.getByRole('button', { name: 'Delete Broadcast' })
  ).toBeVisible()
})

test('phone provides read-only workspace sections and a desktop fallback',async ({authenticatedPageWithData:page})=>{
  await page.setViewportSize({width:375,height:812})
  await page.route('**/api/analytics.query*',route=>route.fulfill({json:{data:[{count_sent:12,sessions:39}]}}))
  await page.route('**/api/messages.list*',route=>route.fulfill({json:{messages:[]}}))
  for (const [path,title] of [['','Dashboard'],['/contacts','Contacts'],['/logs','Logs'],['/transactional-notifications','Transactional'],['/automations','Automations'],['/web-analytics/dashboard','Web Analytics']]){
    await page.goto('/console/workspace/test-workspace'+path)
    await expect(page.getByRole('heading',{name:title})).toBeVisible()
    await expect(page.getByText('Read only')).toBeVisible()
    await expect(page.getByRole('navigation')).toBeVisible()
    if(!path) await expect(page.getByText('12',{exact:true})).toBeVisible()
    if(path.includes('web-analytics')) await expect(page.getByText('39',{exact:true})).toBeVisible()
  }
  await page.goto('/console/workspace/test-workspace/settings/general')
  await expect(page.getByText('Open the full console to view this page.')).toBeVisible()
})
