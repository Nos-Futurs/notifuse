import { test, expect } from '../fixtures/auth'
test('configure, preview and remove a display rule', async ({ authenticatedPage: page }, info) => {
  await page.route('**/api/templates.compile', (r) => {
    const tree = r.request().postDataJSON().visual_editor_tree
    const rule = tree?.children?.[0]?.children?.[0]?.children?.[0]?.children?.[0]?.display_condition
    return r.fulfill({
      json: {
        success: true,
        html:
          'NF_RULE_CHECK ' + (rule?.rules[0].variable === 'contact.email' ? 'NF_RULE_MATCH' : ''),
        mjml: '<mjml/>',
      },
    })
  })
  await page.goto('/console/workspace/test-workspace/templates')
  await page.getByRole('button', { name: 'Create Template', exact: true }).click()
  await page.getByRole('tab', { name: /2. Template/ }).click()
  await page.getByText('Text', { exact: true }).first().click()
  const button = page.getByRole('button', { name: 'Display condition' })
  await button.click()
  const modal = page.getByRole('dialog', { name: 'Display condition' })
  const input = modal.getByPlaceholder('order.total')
  await input.fill('unknown')
  await expect(modal.getByText('Hidden with test data')).toBeVisible()
  await input.fill('contact.email')
  await expect(modal.getByText('Visible with test data')).toBeVisible()
  await page.screenshot({ path: info.outputPath('condition.png'), animations: 'disabled' })
  await modal.getByRole('button', { name: 'Apply' }).click()
  await button.click()
  await expect(input).toHaveValue('contact.email')
  await modal.getByText('Remove condition').click()
  await button.click()
  await expect(input).toHaveValue('')
})
