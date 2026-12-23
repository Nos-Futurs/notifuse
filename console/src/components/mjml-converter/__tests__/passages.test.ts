import { expect, test } from 'vitest'
import { convertMjmlToJsonBrowser as read } from '../mjml-to-json-browser'
test('a loop and its markup import together', () => {
  const loop =
    '{% for item in items %}<mj-section><mj-column><mj-text>{{ item.price }}</mj-text></mj-column></mj-section>{% endfor %}'
  const tree = read('<mjml><mj-body>' + loop + '<mj-section/></mj-body></mjml>')
  expect(tree.children?.[0].children).toMatchObject([
    { type: 'mj-liquid', content: loop },
    { type: 'mj-section' },
  ])
})
test('conditional blocks survive nested Liquid', () => {
  const rule = { match: 'all', rules: [{ variable: 'name', operator: 'eq', value: 'café' }] }
  const raw = '{% if order.total < 2 %}<mj-image src="https://example.org/" />{% endif %}'
  const tree = read(
    `<mjml><mj-body>{% comment %}notifuse:condition ${JSON.stringify(rule)}{% endcomment %}{% if name %}<mj-section><mj-column>{% comment %}notifuse:liquid{% endcomment %}${raw}{% comment %}/notifuse:liquid{% endcomment %}</mj-column></mj-section>{% endif %}{% comment %}/notifuse:condition{% endcomment %}</mj-body></mjml>`,
  )
  expect(tree.children?.[0].children).toMatchObject([
    {
      type: 'mj-section',
      display_condition: rule,
      children: [{ children: [{ type: 'mj-liquid', content: raw }] }],
    },
  ])
})
