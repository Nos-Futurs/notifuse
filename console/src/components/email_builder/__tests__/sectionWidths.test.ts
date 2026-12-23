import { expect, test } from 'vitest'
import { fitSections, groupPlaceholder } from '../sectionWidths'
import type { BaseBlock } from '../types'
test('groups share a row with columns while preserving existing proportions', () => {
  const before: BaseBlock = {
    id: 's',
    type: 'mj-section',
    children: [
      { id: 'a', type: 'mj-column', attributes: { width: '60%' } },
      { id: 'b', type: 'mj-column', attributes: { width: '40%' } },
    ],
  }
  const next = structuredClone(before)
  next.children!.push({ id: 'c', type: 'mj-group' })
  fitSections(before, next)
  expect(groupPlaceholder(next, 'c')).toBe('33.33333%')
  expect(next.children!.map((c) => c.attributes?.width)).toEqual(['40%', '26.66667%', undefined])
  const fixed = structuredClone(next)
  fixed.children![2].attributes = { width: '25%' }
  fitSections(next, fixed)
  expect(fixed.children!.map((c) => c.attributes?.width)).toEqual(['45%', '30%', '25%'])
  const removed = structuredClone(fixed)
  removed.children!.pop()
  fitSections(fixed, removed)
  expect(removed).toEqual(before)
})

test.each(['mj-group','mj-section'] as const)('adding, reordering and removing columns preserves proportions in %s',type=>{
 const row:BaseBlock={id:'row',type,children:['75%','25%'].map((width,i)=>({id:String(i),type:'mj-column',attributes:{width}}))}
 const next=structuredClone(row)
 next.children!.push({id:'extra',type:'mj-column'})
 for(const c of next.children!)c.attributes={width:'33.333%'}
 fitSections(row,next)
 expect(next.children!.map(c=>c.attributes?.width)).toEqual(['50%','16.66667%','33.33333%'])
 const removed=structuredClone(next)
 removed.children!.pop()
 removed.children!.reverse()
 fitSections(next,removed)
 expect(removed.children!.map(c=>c.attributes?.width)).toEqual(['25%','75%'])
 const edited=structuredClone(row)
 edited.children![0].attributes={width:'42%'}
 fitSections(row,edited)
 expect(edited.children![0].attributes.width).toBe('42%')
})
