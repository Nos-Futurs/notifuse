import { expect, it } from 'vitest'
import { safeMarkup } from './safeMarkup'
import { visitURL } from '../timeline/visitURL'
it('limits visitor pages to authorized domains and paths', () => {
  const home = 'https://shop.example.net'
  expect(visitURL('/orders', undefined, home)).toBe(home + '/orders')
  expect(visitURL('/a', 'docs.example.org', home, ['*.example.org'])).toBe(
    'https://docs.example.org/a',
  )
  for (const path of ['//elsewhere.invalid/', 'https://elsewhere.invalid', 'javascript:void(0)'])
    expect(visitURL(path, undefined, home)).toBeNull()
  for (const domain of ['outside.invalid', 'otherexample.org', 'some.co.uk', 'a.github.io'])
    expect(visitURL('/', domain, home, ['*.example.org', '*.co.uk', '*.github.io'])).toBeNull()
})
it('keeps formatting and Liquid but strips active markup in the editor', () => {
  const html = safeMarkup(
    '<p style="color:red">{{ contact.name }}</p><script>void 0</script><img src="logo.png" onload="void 0"><iframe></iframe>',
  )
  expect(html).toContain('{{ contact.name }}')
  expect(html).toContain('color:red')
  expect(html).not.toMatch(/script|onload|iframe/)
})
