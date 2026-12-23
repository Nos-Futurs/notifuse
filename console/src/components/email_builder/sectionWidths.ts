import type { BaseBlock } from './types'

const slots = (section: BaseBlock) =>
  section.children?.filter((c) => c.type === 'mj-column' || c.type === 'mj-group') || []
const percent = (x: number) => Number(x.toFixed(5)) + '%'
export function groupPlaceholder(tree: BaseBlock, id: string): string | undefined {
  if (tree.type === 'mj-section' && tree.children?.some((c) => c.id === id))
    return percent(100 / slots(tree).length)
  for (const child of tree.children || []) {
    const width = groupPlaceholder(child, id)
    if (width) return width
  }
}
function sections(tree: BaseBlock, out = new Map<string, BaseBlock>()) {
  if (tree.type === 'mj-section') out.set(tree.id, tree)
  else for (const child of tree.children || []) sections(child, out)
  return out
}
function widths(nodes: BaseBlock[]) {
  return nodes
    .map((n) => [n.id, n.type === 'mj-group' ? n.attributes?.width : ''])
    .sort()
    .join(';')
}
// Only adjust affected siblings. An unrelated text edit must never rewrite a layout.
export function fitSections(before: BaseBlock, after: BaseBlock, defaultWidth?: string) {
  const old = sections(before)
  for (const [id, section] of sections(after)) {
    const previous = old.get(id)
    if (!previous) continue
    const past = slots(previous)
    const next = slots(section)
    if (widths(past) === widths(next)) continue
    if (![...past, ...next].some((n) => n.type === 'mj-group')) continue
    const columns = next.filter((n) => n.type === 'mj-column')
    const prior = new Map(past.map((c) => [c.id, c.attributes?.width]))
    const weights = columns.map((c) => {
      const width = prior.get(c.id) || c.attributes?.width
      return width?.endsWith('%') && parseFloat(width) > 0 ? parseFloat(width) : 100 / next.length
    })
    const total = weights.reduce((a, b) => a + b, 0)
    let remaining = 100
    for (const item of next) {
      if (item.type !== 'mj-group') continue
      const width = item.attributes?.width || defaultWidth
      if (width && !width.endsWith('%')) {
        remaining = 0
        break
      }
      remaining -= width ? parseFloat(width) : 100 / next.length
    }
    if (remaining > 0 && total > 0)
      columns.forEach((column, i) => {
        column.attributes = {
          ...column.attributes,
          width: percent((remaining * weights[i]) / total),
        }
      })
  }
}
