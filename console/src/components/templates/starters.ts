import type { Workspace } from '../../services/api/workspace'
import type { BaseBlock, EmailBlock } from '../email_builder/types'
import words from './starterCopy.json'

const names =
  'simple verification password confirm invite receipt order shipping cart offer newsletter announcement event welcome return unsubscribe'.split(
    ' ',
  )
const details = [
  '',
  'code',
  '',
  '',
  '',
  'amount',
  'order_number',
  'tracking_number',
  'product',
  'discount',
  'headline',
  'announcement',
  'event_date',
  '',
  'headline',
  '',
]
export function starters(workspace: Workspace) {
  const locale = workspace.settings.default_language?.split(/[-_]/)[0].toLowerCase()
  const copy = Object.prototype.hasOwnProperty.call(words, locale)
    ? words[locale as keyof typeof words]
    : words.en
  return names.map((id, i) => {
    const [title, body, action] = copy[i]
    const category =
      ({ 3: 'opt_in', 13: 'welcome', 15: 'unsubscribe' } as Record<number, string>)[i] ||
      (i > 0 && i < 8 ? 'transactional' : 'marketing')
    const color = ['#383c65', '#155c57', '#88432f', '#384f89'][i % 4]
    const field = details[i]
    const url =
      i === 3
        ? 'confirm_subscription_url'
        : i === 15
          ? 'notification_center_url'
          : i < 8 || !workspace.settings.website_url
            ? 'action_url'
            : 'workspace.website_url'
    const brand = (workspace.name || '').replace(/[&<>{}]/g, (c) => '&#' + c.charCodeAt(0) + ';')
    const values: Record<string, string> = {
      code: '627 409',
      amount: '€42.00',
      order_number: '#4821',
      tracking_number: 'PKG-274',
      product: 'Atlas',
      discount: 'HELLO15',
      headline: workspace.name,
      announcement: workspace.name,
      event_date: '15/04 · 18:00',
    }
    function create(): EmailBlock {
      let count = 0
      const node = (
        type: BaseBlock['type'],
        attributes: Record<string, string> = {},
        children?: BaseBlock[],
        content?: string,
      ): BaseBlock => ({ id: id + '-' + ++count, type, attributes, children, content })
      const text = (s: string, size = '16px', style: Record<string, string> = {}) =>
        node(
          'mj-text',
          {
            fontFamily: 'Arial, sans-serif',
            color: '#242834',
            fontSize: size,
            lineHeight: '150%',
            padding: '8px 26px',
            ...style,
          },
          undefined,
          s,
        )
      const section = (blocks: BaseBlock[], bg = '#ffffff') =>
        node('mj-section', { backgroundColor: bg, padding: '16px 0' }, [
          node('mj-column', {}, blocks),
        ])
      const logo = workspace.settings.logo_url
      const header = logo
        ? node('mj-image', {
            src: logo,
            alt: brand,
            width: '120px',
            align: 'left',
            padding: '8px 26px',
          })
        : text(brand, '17px', { color, fontWeight: 'bold' })
      const main: BaseBlock[] = []
      if (i)
        main.push(text('<h1 style="font-size:26px;line-height:1.2;margin:0">' + title + '</h1>'))
      main.push(text('<p style="margin:0">' + body + '</p>'))
      if (field)
        main.push(
          text('{{ ' + field + ' }}', i === 1 ? '30px' : '20px', {
            color,
            fontWeight: 'bold',
            align: i === 1 ? 'center' : 'left',
          }),
        )
      if (action)
        main.push(
          node(
            'mj-button',
            {
              backgroundColor: color,
              align: 'left',
              borderRadius: '6px',
              href: '{{ ' + url + ' }}',
              fontSize: '16px',
              padding: '16px 26px',
            },
            undefined,
            action,
          ),
        )
      const [leave, manage] = copy[16]
      const footer = [brand]
      if (category === 'marketing' || category === 'welcome')
        footer.push(
          '<a href="{{ unsubscribe_url }}">' + leave + '</a>',
          '<a href="{{ notification_center_url }}">' + manage + '</a>',
        )
      return node('mjml', {}, [
        node('mj-head', {}, [node('mj-attributes', {}, [])]),
        node('mj-body', { width: '560px', backgroundColor: '#f2f4f6' }, [
          section([header]),
          section(main),
          section([text(footer.join(' · '), '13px', { color: '#525866' })], '#f2f4f6'),
        ]),
      ]) as EmailBlock
    }
    return {
      id,
      title,
      category,
      body,
      color,
      action,
      create,
      testData: {
        ...(field ? { [field]: values[field] } : {}),
        ...(url === 'action_url' && action
          ? { action_url: workspace.settings.website_url || 'https://example.org/' }
          : {}),
      },
    }
  })
}
export type Starter = ReturnType<typeof starters>[number]
