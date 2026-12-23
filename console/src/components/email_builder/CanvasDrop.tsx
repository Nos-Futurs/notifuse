import React, { useState } from 'react'
import { useLingui } from '@lingui/react/macro'
import { EmailBlockClass as Block } from './EmailBlockClass'
import type { EmailBlock } from './types'
import { canPlace, type Source, type Slot } from './placement'

type Hint = { left: number; top: number; width: number; slot?: Slot; label: string }
export function CanvasDrop({
  tree,
  source,
  insert,
  end,
  children,
}: {
  tree: EmailBlock
  source: Source | null
  insert: (s: Source, slot: Slot) => void
  end: () => void
  children: React.ReactNode
}) {
  const { t } = useLingui()
  const [hint, show] = useState<Hint>()
  const locate = (event: React.DragEvent<HTMLDivElement>, src: Source): Hint => {
    const canvas = event.currentTarget.getBoundingClientRect()
    const ancestors: { node: EmailBlock; bounds: DOMRect }[] = []
    let el = (event.target as HTMLElement).closest<HTMLElement>('[data-block-id]')
    while (el && event.currentTarget.contains(el)) {
      const node = Block.findBlockById(tree, el.dataset.blockId!)
      if (node && node.id !== ancestors.at(-1)?.node.id)
        ancestors.push({ node, bounds: el.getBoundingClientRect() })
      el = el.parentElement?.closest<HTMLElement>('[data-block-id]') ?? null
    }
    const choices: Hint[] = []
    for (const [i, { node, bounds }] of ancestors.entries()) {
      if (!canPlace(node, src, tree)) continue
      const child = ancestors[i - 1]
      const index = child ? (node.children?.findIndex((c) => c.id === child.node.id) ?? -1) : -1
      const rect = child?.bounds ?? bounds
      const horizontal = child && ['mj-group', 'mj-section'].includes(node.type)
      const after = horizontal
        ? event.clientX > rect.left + rect.width / 2
        : event.clientY > rect.top + rect.height / 2
      const slot = {
        parent: node,
        index: index < 0 ? (after ? (node.children?.length ?? 0) : 0) : index + Number(after),
      }
      choices.push({
        slot,
        left: Math.max(canvas.left, bounds.left),
        top: Math.max(canvas.top, Math.min(canvas.bottom - 3, after ? rect.bottom : rect.top)),
        width: Math.min(canvas.width, bounds.width),
        label: Block.from(node).getLabel(),
      })
    }
    return choices.length
      ? choices[
          Math.max(
            0,
            choices.length - 1 - Math.floor(Math.max(0, event.clientX - choices[0].left) / 34),
          )
        ]
      : {
          left: canvas.left + 10,
          top: event.clientY,
          width: 0,
          label: t`This block does not fit here.`,
        }
  }
  return (
    <div
      className="flex-1 min-h-0 overflow-hidden"
      data-email-canvas
      onDragOverCapture={(e) => {
        if (!source) return
        e.preventDefault()
        e.stopPropagation()
        const next = locate(e, source)
        e.dataTransfer.dropEffect = next.slot ? (source.moving ? 'move' : 'copy') : 'none'
        show(next)
      }}
      onDragLeave={(e) => {
        if (!(e.relatedTarget instanceof Node) || !e.currentTarget.contains(e.relatedTarget))
          show(undefined)
      }}
      onDropCapture={(e) => {
        if (!source) return
        e.preventDefault()
        e.stopPropagation()
        const { slot } = locate(e, source)
        show(undefined)
        end()
        if (slot) insert(source, slot)
      }}
    >
      {children}
      {source && hint && (
        <div
          style={{
            position: 'fixed',
            pointerEvents: 'none',
            zIndex: 4100,
            left: hint.left,
            top: hint.top,
            width: hint.width,
            borderTop: '3px solid #6c57da',
          }}
        >
          <span
            style={{
              position: 'absolute',
              bottom: 3,
              whiteSpace: 'nowrap',
              fontSize: 12,
              padding: '2px 6px',
              background: hint.slot ? '#5c48be' : '#9d3621',
              borderRadius: 3,
              color: 'white',
            }}
          >
            {hint.label}
          </span>
        </div>
      )}
    </div>
  )
}
