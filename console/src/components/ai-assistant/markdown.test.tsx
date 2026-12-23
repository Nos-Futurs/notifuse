import { render, screen } from '@testing-library/react'
import { XMarkdown } from '@ant-design/x-markdown'
import { expect, it } from 'vitest'

it('renders structured assistant messages with the installed HTML parser', () => {
  render(
    <XMarkdown openLinksInNewTab>
      {'**Summary**\n\n- [Report](https://example.org/report)\n- `total`'}
    </XMarkdown>
  )
  expect(screen.getByText('Summary').tagName).toBe('STRONG')
  expect(screen.getByRole('link', { name: 'Report' }).getAttribute('target')).toBe('_blank')
  expect(screen.getByText('total').tagName).toBe('CODE')
})
