import type { BaseBlock, EmailBlock } from './types'

export function categoryInstructions(category?: string) {
  const action =
    category === 'marketing' || category === 'welcome'
      ? 'Include visible unsubscribe and preferences links in the footer. Use {{ unsubscribe_url }} and {{ notification_center_url }} as their destinations. Keep the existing footer and its links when changing layouts.'
      : category === 'opt_in'
        ? 'Include a confirmation button linked to {{ confirm_subscription_url }}. Do not include an unsubscribe link.'
        : category === 'transactional'
          ? 'The API sends this email without a mailing list. Omit subscription links and list variables. Use only data keys provided by the caller.'
          : 'Keep existing service links. Do not invent mailing list variables.'
  return [
    'Complete all edits in this response. Build the body before changing the subject and preview. Do not wait between tool calls. End with a brief plain text reply.',
    'Template category: ' + (category || 'unspecified'),
    action,
  ].join('\n')
}

function body(tree?: BaseBlock | null) {
  return tree?.children?.find((child) => child.type === 'mj-body')
}
function includesLink(block: BaseBlock): boolean {
  return (
    /{{-?\s*(unsubscribe_url|notification_center_url)\b/.test(
      [block.content, block.attributes?.href].join(' '),
    ) || !!block.children?.some(includesLink)
  )
}

// The final linked section is owned by the workspace. Keep its branding,
// destinations and translated copy intact when replacing the rest of the layout.
export function keepFooter(
  category: string | undefined,
  next: EmailBlock,
  current?: EmailBlock | null,
): EmailBlock {
  if (category !== 'marketing' && category !== 'welcome') return next
  const previous = body(current)?.children?.at(-1)
  const target = body(next)
  if (
    !previous ||
    !includesLink(previous) ||
    !target?.children?.length ||
    (body(current)?.children?.length ?? 0) < 2
  )
    return next
  const linked = target.children.findIndex(includesLink)
  if (linked >= 0 && (linked === 0 || linked !== target.children.length - 1)) return next
  const replacement = structuredClone(next)
  const content = body(replacement)!
  const sections = content.children ?? []
  const last = sections.at(-1)
  content.children = [
    ...sections.slice(0, last && includesLink(last) ? -1 : sections.length),
    structuredClone(previous),
  ]
  return replacement
}
