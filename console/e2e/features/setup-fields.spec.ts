import { test, expect } from '@playwright/test'
test('wizard accepts mixed settings, retains EHLO and waits for installation', async ({
  page,
}, info) => {
  let payload: Record<string, unknown> | undefined
  let installed = false
  await page.route('**/config.js*', (route) =>
    route.fulfill({
      contentType: 'application/javascript',
      body: 'window.API_ENDPOINT=window.location.origin;window.IS_INSTALLED=false;',
    }),
  )
  await page.route('**/api/setup.status*', (route) =>
    route.fulfill({
      json: {
        is_installed: installed,
        api_endpoint_configured: true,
        smtp_bridge_configured: true,
        overrides: { smtp_host: true, oidc_client_id: true },
      },
    }),
  )
  await page.route('**/api/setup.initialize*', (route) => {
    payload = route.request().postDataJSON()
    return route.fulfill({ json: { success: true } })
  })
  await page.goto('/console/setup')
  await page.locator('#root_email').fill('first@example.org, second@example.org')
  await expect(page.locator('#smtp_host')).toBeDisabled()
  await page.locator('#smtp_from_email').fill('from@example.org')
  await page.locator('#smtp_ehlo_hostname').fill('mail.example.org')
  await page.getByText('Advanced Settings', { exact: true }).click()
  await page.locator('#oidc_enabled').click()
  await expect(page.locator('#oidc_client_id')).toBeDisabled()
  await page.locator('#oidc_issuer_url').fill('https://id.example.org')
  await page.locator('#oidc_client_secret').fill('fake')
  await page.locator('#oidc_redirect_uri').fill('https://app.example.org/callback')
  await page.locator('#oidc_scopes').fill('openid email')
  await page.evaluate(() =>
    Promise.all(
      document
        .getAnimations()
        .filter((a) => a.effect?.getTiming().iterations !== Infinity)
        .map((a) => a.finished.catch(() => {})),
    ),
  )
  await page.screenshot({ path: info.outputPath('setup.png'), fullPage: true })
  await page.getByRole('button', { name: 'Complete Setup' }).click()
  await expect
    .poll(() => payload)
    .toMatchObject({
      check_for_updates: true,
      smtp_ehlo_hostname: 'mail.example.org',
      oidc_scopes: 'openid email',
      oidc_redirect_uri: 'https://app.example.org/callback',
    })
  await expect(page.getByText('Waiting for server restart...')).toBeVisible()
  installed = true
  await expect(page.getByRole('button', { name: 'Go to Sign In' })).toBeEnabled()
})
