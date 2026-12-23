import React from 'react'
import { Alert, Button, InputNumber, Select, Space } from 'antd'
import { useLingui } from '@lingui/react/macro'
import type { BaseBlock, EmailBlock } from './types'

const signature = '/* notifuse-heading-levels */'
const defaults = [28, 22, 19, 17, 15, 14].map((size) => ({
  size,
  weight: 700,
  leading: 1.3,
  space: 12,
}))
const managed = (b: BaseBlock) => b.type === 'mj-style' && b.content?.startsWith(signature)

export function stylesFor(tree: BaseBlock) {
  const css =
    tree.children?.find((b) => b.type === 'mj-head')?.children?.find(managed)?.content || ''
  return defaults.map((d, i) => {
    const body = css.split('h' + (i + 1) + ' {')[1]?.split('}')[0]
    if (!body) return d
    const [size, weight, leading, space] = Array.from(body.matchAll(/:\s*([0-9.]+)/g), (m) =>
      Number(m[1]),
    )
    return [size, weight, leading, space].every(Number.isFinite) && size && leading
      ? { size, weight, leading, space }
      : d
  })
}

export function writeStyles(tree: EmailBlock, styles = defaults) {
  const copy: BaseBlock = structuredClone(tree)
  copy.children ??= []
  let head = copy.children.find((b) => b.type === 'mj-head')
  if (!head) {
    head = { type: 'mj-head', id: crypto.randomUUID(), children: [] }
    copy.children.unshift(head)
  }
  head.children ??= []
  let style = head.children.find(managed)
  if (!style) {
    style = { type: 'mj-style', id: crypto.randomUUID(), attributes: { inline: 'inline' } }
    head.children.unshift(style)
  }
  style.content =
    signature +
    '\n' +
    styles
      .map(
        ({ size, weight, leading, space }, i) =>
          'h' +
          (i + 1) +
          ' { font-size: ' +
          size +
          'px; font-weight: ' +
          weight +
          '; line-height: ' +
          leading +
          '; margin-bottom: ' +
          space +
          'px; }',
      )
      .join('\n')
  return copy as EmailBlock
}

export function outline(tree: BaseBlock) {
  const skips = new Map<string, number[]>()
  let level = 0
  function visit(b: BaseBlock) {
    if (b.type === 'mj-text') {
      for (const m of (b.content || '').matchAll(/<h([1-6])\b/gi)) {
        const next = Number(m[1])
        if (level && next > level + 1) skips.set(b.id, [...(skips.get(b.id) || []), next])
        level = next
      }
    }
    b.children?.forEach(visit)
  }
  visit(tree)
  return { skips, hasHeading: !!level }
}

export const Headings = React.createContext(new Map<string, number[]>())
export function HeadingWarning({ id }: { id?: string }) {
  const { t } = useLingui()
  const skipped = React.useContext(Headings)
  const levels = id ? skipped.get(id) : Array.from(skipped.values()).flat()
  if (!levels?.length) return null
  return (
    <Alert
      type="warning"
      showIcon
      message={t`Skipped heading level` + ' · ' + levels.map((n) => 'H' + n).join(', ')}
    />
  )
}

export function HeadingSettings({
  tree,
  save,
}: {
  tree: EmailBlock
  save: (tree: EmailBlock) => void
}) {
  const { t } = useLingui()
  const [index, select] = React.useState(0)
  const styles = stylesFor(tree)
  return (
    <div className="p-5">
      <strong>{t`Headings`}</strong>
      <Space direction="vertical" className="mt-3 w-full">
        <Select
          style={{ width: '100%' }}
          value={index}
          options={styles.map((_, value) => ({ value, label: 'H' + (value + 1) }))}
          onChange={select}
        />
        {(
          [
            ['size', t`Font size`, 8, 120, 1],
            ['weight', t`Font weight`, 100, 900, 100],
            ['leading', t`Line height`, 1, 4, 0.1],
            ['space', t`Bottom margin`, 0, 100, 1],
          ] as const
        ).map(([field, label, min, max, step]) => (
          <label key={field} className="flex items-center justify-between">
            {label}
            <InputNumber
              size="small"
              min={min}
              max={max}
              step={step}
              value={styles[index][field]}
              onChange={(n) => {
                if (n !== null) {
                  styles[index] = { ...styles[index], [field]: n }
                  save(writeStyles(tree, styles))
                }
              }}
            />
          </label>
        ))}
        <Button onClick={() => save(writeStyles(tree))}>{t`Reset`}</Button>
      </Space>
    </div>
  )
}
