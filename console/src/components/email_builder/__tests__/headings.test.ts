import { expect, test } from 'vitest'
import { outline, stylesFor, writeStyles } from '../Headings'
import type { EmailBlock } from '../types'
test('heading hierarchy and inline styles survive editing', () => {
  const tree = {
    type: 'mjml',
    id: 'root',
    children: [
      { id: 'one', type: 'mj-text', content: '<h1>One</h1>' },
      { id: 'two', type: 'mj-text', content: '<h3>Two</h3>' },
    ],
  } as unknown as EmailBlock
  const styled = writeStyles(tree)
  expect(outline(styled).skips.get('two')).toEqual([3])
  const styles = stylesFor(styled)
  styles[2] = { size: 36, weight: 400, leading: 1.75, space: 15 }
  const next = writeStyles(styled, styles)
  expect(stylesFor(next)).toEqual(styles)
  expect(next.children?.[0].children).toHaveLength(1)
  expect(tree.children).toHaveLength(2)
})
