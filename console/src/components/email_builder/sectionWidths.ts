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
  if (tree.type === 'mj-section' || tree.type==='mj-group') out.set(tree.id, tree)
  for (const child of tree.children || []) sections(child, out)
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
    if (![...past,...next].some(n=>n.type==='mj-group')) {
      // The editor may assign equal widths while changing the layout. Recover
      // the ratios of surviving columns only for a complete percentage row.
      const prior=new Map(past.map(c=>[c.id,c.attributes?.width]))
      const sum=past.reduce((n,c)=>n+parseFloat(c.attributes?.width??''),0)
      if(!past.length||!next.length||!past.every(c=>c.attributes?.width?.endsWith('%')&&parseFloat(c.attributes.width)>0)||Math.abs(sum-100)>0.01)continue
      const keep=next.filter(c=>prior.has(c.id))
      if(!keep.length)continue
      if(widths(past)===widths(next)&&past.every((c,i)=>c.id===next[i].id))continue
      const weight=keep.reduce((n,c)=>n+parseFloat(prior.get(c.id)!),0)
      const part=100/next.length
      for(const col of next){
        const previous=prior.get(col.id)
        const width=previous?part*keep.length*parseFloat(previous)/weight:part
        col.attributes={...col.attributes,width:percent(width)}
      }
      continue
    }
    if (widths(past) === widths(next)) continue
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
