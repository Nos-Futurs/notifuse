import { EmailBlockClass as Block } from './EmailBlockClass'
import type { EmailBlock, MJMLComponentType, SavedBlock } from './types'
export type Source = { type: MJMLComponentType; saved?: SavedBlock; moving?: string }
export type Slot = { parent: EmailBlock; index: number }
export function parentOf(tree: EmailBlock, id: string) {
  const key = Block.getAncestorIds(tree, id).at(-1)
  return key ? Block.findBlockById(tree, key) : null
}
export function canPlace(parent: EmailBlock, source: Source, tree: EmailBlock) {
  if (!Block.from(parent).canAcceptChild(source.type)) return false
  if (
    source.moving &&
    (source.moving === parent.id || Block.getAncestorIds(tree, parent.id).includes(source.moving))
  )
    return false
  return true
}
// Insertion gaps refer to the original children. Removal shifts later gaps.
export function afterRemoval(slot: Slot, id: string) {
  const from = slot.parent.children?.findIndex((c) => c.id === id) ?? -1
  return slot.index - Number(from >= 0 && from < slot.index)
}
export function insertion(
  tree: EmailBlock,
  selection: EmailBlock | null,
  source: Source,
): Slot | null {
  const body = Block.findBlockByType(tree, 'mj-body')
  if (!body) return null
  let focus = (selection && Block.findBlockById(body, selection.id)) || body
  while (true) {
    if (canPlace(focus, source, tree)) return { parent: focus, index: focus.children?.length ?? 0 }
    const parent = parentOf(tree, focus.id)
    if (!parent || parent.type === 'mjml') break
    if (canPlace(parent, source, tree))
      return { parent, index: (parent.children?.findIndex((c) => c.id === focus.id) ?? -1) + 1 }
    focus = parent
  }
  function descend(node: EmailBlock): Slot | null {
    if (canPlace(node, source, tree)) return { parent: node, index: node.children?.length ?? 0 }
    for (const child of node.children ?? []) {
      const result = descend(child)
      if (result) return result
    }
    return null
  }
  return descend((selection && Block.findBlockById(body, selection.id)) || body)
}
export function sample(block: EmailBlock): string {
  const own =
    ('content' in block && typeof block.content === 'string' ? block.content : '') ||
    String((block.attributes as { alt?: string })?.alt ?? '')
  const plain = own
    .replace(/<[^>]*>/g, ' ')
    .replace(/&nbsp;/g, ' ')
    .replace(/&amp;/g, '&')
    .replace(/\s+/g, ' ')
    .trim()
  if (plain) return Array.from(plain).slice(0, 60).join('')
  for (const child of block.children ?? []) {
    const value = sample(child)
    if (value) return value
  }
  return ''
}
