import {test, expect,setupApiMocks} from '../fixtures/auth'
test('account security shows the setup key then ten one-time codes',async ({authenticatedPageWithData:page},info)=>{
 let enabled=false
 await page.route('**/api/user.twoFactor.*',r=>{
 const op=r.request().url().split('.').pop()
 if(op==='status')return r.fulfill({json:{enabled,recovery_codes_remaining:enabled?10:0}})
 if(op==='setup')return r.fulfill({json:{secret:'MOCKTEST',otpauth_uri:'otpauth://totp/Notifuse:demo?secret=MOCKTEST'}})
 expect(r.request().postDataJSON().code).toBe('123456')
 enabled=true
 return r.fulfill({json:{success:true,recovery_codes:Array.from({length:10},(_,i)=>'EXAMPLE-CODE-'+i)}})
 })
 await page.goto('/console/workspace/test-workspace/broadcasts')
 await page.getByRole('button',{name:'test@example.com'}).click()
 await page.getByText('Account security',{exact:true}).click()
 await page.getByRole('button',{name:'Set up authenticator'}).click()
 await expect(page.getByText('MOCKTEST')).toBeVisible()
 await page.getByLabel('Authenticator code').fill('123456')
 await page.screenshot({path:info.outputPath('setup.png'),animations:'disabled'})
 await page.getByRole('button',{name:'Set up authenticator'}).click()
 await expect(page.getByText(/EXAMPLE-CODE-9/)).toBeVisible()
 await page.getByText('I saved my codes').click()
 await expect(page.getByText(/Recovery codes remaining/)).toBeVisible()
})

test('enrollment withholds the bearer until verification and code acknowledgement',async ({page})=>{
 await setupApiMocks(page,{withData:true})
 await page.route('**/api/user.signin',r=>r.fulfill({json:{code:'654321'}}))
 await page.route('**/api/user.verify',r=>r.fulfill({json:{two_factor_required:true,challenge_token:'opaque',secret:'MOCKTEST',otpauth_uri:'otpauth://totp/Notifuse:demo?secret=MOCKTEST'}}))
 await page.route('**/api/user.twoFactor.verify',r=>{
 expect(r.request().postDataJSON()).toEqual({code:'123456',challenge_token:'opaque'})
 return r.fulfill({json:{token:'test-token-for-e2e',recovery_codes:['TEST-CODE']}})
 })
 await page.goto('/console/signin?email=test%40example.com')
 await page.getByLabel('Authenticator code').fill('123456')
 const session=()=>page.evaluate(()=>localStorage.getItem('auth_token'))
 expect(await session()).toBeNull()
 await page.getByRole('button',{name:'Sign In',exact:true}).click()
 await expect(page.getByText('TEST-CODE')).toBeVisible()
 expect(await session()).toBeNull()
 await page.getByText('I saved my codes').click()
 await expect.poll(session).toBe('test-token-for-e2e')
})
