import { test, expect } from '../fixtures/auth'
import { mockContacts } from '../fixtures/mock-data'
test('contact link, previous and next, edit cancellation and refresh', async ({
  authenticatedPageWithData: page,
}, info) => {
  await page.route('**/api/contacts.list*', (route) => {
    const target = new URL(route.request().url()).searchParams.get('exact_email')
    return route.fulfill({
      json: {
        contacts: target ? mockContacts.filter((row) => row.email === target) : mockContacts,
      },
    })
  })
  await page.route('**/api/timeline.list*', (r) => r.fulfill({ json: { entries: [] } }))
  await page.goto('/console/workspace/test-workspace/contacts')
  await page.getByRole('link', { name: 'john@example.com', exact: true }).click()
  const drawer = page.getByRole('dialog', { name: 'Contact Details' })
  await expect(drawer.getByText('john@example.com', { exact: true })).toBeVisible()
  await drawer.getByText('John', { exact: true }).first().click()
  const field = drawer.locator('.contact-details input').first()
  await field.fill('Temporary')
  await field.press('j')
  await field.press('Escape')
  await expect(field).toBeHidden()
  await expect(drawer.getByText('John', { exact: true }).first()).toBeVisible()
  await page.keyboard.press('j')
  await expect(drawer.getByText('Jane', { exact: true }).first()).toBeVisible()
  await expect(page).toHaveURL(/contact=jane/)
  await page.reload()
  await expect(drawer.getByText('Jane', { exact: true }).first()).toBeVisible()
  await page.screenshot({ path: info.outputPath('contact.png'), animations: 'disabled' })
  await page.keyboard.press('k')
  await expect(drawer.getByText('John', { exact: true }).first()).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(drawer).toBeHidden()
  await expect(page).not.toHaveURL(/contact=/)
})

test('contacts rail routes to a list, a segment and the filter picker', async ({
  authenticatedPageWithData: page,
}, info) => {
  await page.goto('/console/workspace/test-workspace/contacts')
  const rail = page.locator('.audience-nav')
  await rail.getByRole('link', { name: 'Newsletter' }).first().click()
  await expect(page).toHaveURL(/list_id=list-1/)
  await rail.getByText('Active Users', { exact: true }).click()
  await expect(page).toHaveURL(/seg-1/)
  await expect(page.getByRole('button', { name: 'Recompute', exact: true })).toBeVisible()
  await page.getByRole('button', { name: 'Filter', exact: true }).click()
  await page.getByRole('menuitem', { name: 'First Name', exact: true }).click()
  const edit = page.locator('.ant-popover:visible input').first()
  await edit.fill('Jo')
  await page.getByRole('button', { name: 'Confirm', exact: true }).click()
  await expect(page.getByRole('button', { name: 'First Name contains Jo' })).toBeVisible()
  await expect(page).toHaveURL(/first_name=Jo/)
  await page.screenshot({ path: info.outputPath('rail.png'), animations: 'disabled' })
})

test('contact totals and bounded visit details',async({authenticatedPageWithData:page},info)=>{
 await page.route('**/api/messages.count?**',r=>r.fulfill({json:{total:31,delivered:30,opened:12,clicked:8}}))
 const at='2026-03-29T01:15:00Z'
 const steps=Array.from({length:51},(_,i)=>({at,kind:i===1?'goal':'page',path:'/path/'+i,goal:i===1?'Registration':''}))
 await page.route('**/api/timeline.list*',r=>r.fulfill({json:{timeline:[
 {id:'web',kind:'web.session',entity_type:'web_session',changes:{pageview_count:{new:50}},created_at:at,entity_data:{steps}},
 {id:'mail',kind:'email.sent',entity_type:'message_history',created_at:at,changes:{},entity_data:{template_id:'example',sent_at:at,delivered_at:at,clicked_at:at}}
 ]}}))
 await page.goto('/console/workspace/test-workspace/contacts')
 await page.getByRole('link',{name:'john@example.com',exact:true}).click()
 const drawer=page.getByRole('dialog',{name:'Contact Details'})
 await expect(drawer.getByLabel('Message activity')).toContainText('31')
 await drawer.getByText('Pages and goals').click()
 await expect(drawer.getByText('Showing the first 50 events')).toBeVisible()
 await expect(drawer.getByText(/Registration/)).toBeVisible()
 await expect(drawer.getByText('/path/50',{exact:true})).toHaveCount(0)
 await page.screenshot({path:info.outputPath('journey.png'),animations:'disabled'})
})
