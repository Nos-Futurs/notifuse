import { expect, it } from 'vitest'
import type { EmailBlock } from './types'
import { keepFooter, categoryInstructions } from './categoryInstructions'
it('preserves the shared footer without duplicating generated links or changing the input', () => {
  const draft = (text: string) =>
    ({
      id: 'tree',
      type: 'mjml',
      children: [
        {
          id: 'body',
          type: 'mj-body',
          children: [
            {
              id: 'article',
              type: 'mj-section',
              children: [{ id: 'copy', type: 'mj-text', content: 'News' }],
            },
            {
              id: 'section',
              type: 'mj-section',
              children: [{ id: 'link', type: 'mj-text', content: text }],
            },
          ],
        },
      ],
    }) as unknown as EmailBlock
  const current = draft('Your logo {{ unsubscribe_url }}')
  const generated = draft('New logo {{ notification_center_url }}')
  expect(keepFooter('marketing', generated, current)).toEqual(current)
  expect(keepFooter('transactional', generated, current)).toBe(generated)
  expect(JSON.stringify(generated)).toContain('New logo')
  const combined = draft('News {{ unsubscribe_url }}')
  combined.children![0].children!.shift()
  expect(keepFooter('marketing', combined, current)).toBe(combined)
  expect(keepFooter('marketing', generated, combined)).toBe(generated)
  expect(categoryInstructions('opt_in')).toContain('confirm_subscription_url')
  expect(categoryInstructions('transactional')).not.toContain('unsubscribe_url')
})
