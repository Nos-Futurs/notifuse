import React, { useState } from 'react'
import { App, Button, Dropdown, Input, Modal, Select, Tooltip } from 'antd'
import { useLingui } from '@lingui/react/macro'
import { EmailBlockFactory } from './blocks/EmailBlockFactory'
import { EmailBlockClass as Block } from './EmailBlockClass'
import type { EmailBlock, MJMLComponentType, SavedBlock } from './types'
import { insertion, sample, type Source, type Slot } from './placement'
import './Library.css'
export type Manage = (
  entry: SavedBlock,
  action: 'create' | 'update' | 'delete',
  name: string,
) => Promise<void>
export const DragSource = React.createContext<(source: Source | null) => void>(() => {})
export function BlockSample({ block }: { block: EmailBlock }) {
  const style = (block.attributes ?? {}) as Record<string, string>
  const text = sample(block)
  const button = block.type === 'mj-button'
  return (
    <div
      className="block-sample"
      style={{ backgroundColor: button ? undefined : style.backgroundColor }}
    >
      {block.type === 'mj-divider' ? (
        <hr />
      ) : block.type === 'mj-image' ? (
        <span>
          {Block.from(block).getIcon()} {text}
        </span>
      ) : text ? (
        <span
          style={{
            color: style.color,
            backgroundColor: button ? (style.backgroundColor ?? '#e6e9ff') : undefined,
            borderRadius: button ? 4 : 0,
            padding: button ? '4px 10px' : 0,
          }}
        >
          {text}
        </span>
      ) : (
        <span>
          {Block.from(block).getIcon()} {Block.from(block).getLabel()}
        </span>
      )}
    </div>
  )
}
type Props = {
  tree: EmailBlock
  selected: EmailBlock | null
  entries: SavedBlock[]
  hidden?: string[]
  manage?: Manage
  insert: (source: Source, slot: Slot) => void
}
export function Library({ tree, selected, entries, hidden, manage, insert }: Props) {
  const { t } = useLingui()
  const { message } = App.useApp()
  const start = React.useContext(DragSource)
  const [query, search] = useState('')
  const [type, filter] = useState('all')
  const [edit, setEdit] = useState<{
    entry: SavedBlock
    action: 'rename' | 'replace' | 'duplicate' | 'delete'
  }>()
  const [name, rename] = useState('')
  const [busy, saving] = useState(false)
  const matches = (value: string) =>
    value.toLocaleLowerCase().includes(query.trim().toLocaleLowerCase())
  const all = entries.filter((item) => item.block && !hidden?.includes(item.block.type))
  const basics: MJMLComponentType[] = [
    'mj-section',
    'mj-column',
    'mj-group',
    'mj-wrapper',
    'mj-text',
    'mj-image',
    'mj-button',
    'mj-divider',
    'mj-spacer',
    'mj-social',
    'mj-social-element',
    'mj-raw',
    'mj-liquid',
  ]
  const items = all.filter(
    (item) =>
      (type === 'all' || item.block.type === type) && matches(item.name + ' ' + sample(item.block)),
  )
  const actions = {
    rename: t`Rename`,
    duplicate: t`Duplicate`,
    replace: t`Replace with selected block`,
    delete: t`Delete`,
  }
  const finish = async () => {
    if (!manage || !edit || busy || !name.trim() || new TextEncoder().encode(name).length > 255) return
    const { entry, action } = edit
    if (action === 'replace' && selected?.type !== entry.block.type) return
    saving(true)
    try {
      await manage(
        action === 'replace' && selected ? { ...entry, block: selected } : entry,
        action === 'duplicate' ? 'create' : action === 'delete' ? 'delete' : 'update',
        name.trim(),
      )
      setEdit(undefined)
      search('')
      filter('all')
    } catch (error) {
      message.error(error instanceof Error ? error.message : t`Failed to save template block`)
    } finally {
      saving(false)
    }
  }
  function tile(source: Source, label: string, icon?: React.ReactNode) {
    const { saved } = source
    const slot = insertion(tree, selected, source)
    const props = {
      draggable: true,
      onDragStart: (e: React.DragEvent) => {
        e.dataTransfer.effectAllowed = 'copy'
        e.dataTransfer.setData('text/plain', label)
        start(source)
      },
      onDragEnd: () => start(null),
    }
    const hint = slot ? Block.from(slot.parent).getLabel() : t`Select a compatible container first.`
    const add = () => {
      if (slot) insert(source, slot)
    }
    if (!saved)
      return (
        <Tooltip key={source.type} title={hint}>
          <button
            type="button"
            className="basic-tile"
            {...props}
            aria-disabled={!slot}
            onClick={add}
          >
            {icon}
            <span>{label}</span>
          </button>
        </Tooltip>
      )
    return (
      <article key={saved.id} {...props} className="saved-tile">
        <BlockSample block={saved.block} />
        <div className="saved-row">
          <strong title={label}>{label}</strong>
          <Tooltip title={hint}>
            <Button size="small" disabled={!slot} onClick={add}>{t`Insert`}</Button>
          </Tooltip>
          {manage && (
            <Dropdown
              trigger={['click']}
              menu={{
                items: Object.entries(actions).map(([key, title]) => ({
                  key,
                  label: title,
                  danger: key === 'delete',
                  disabled: key === 'replace' && selected?.type !== source.type,
                })),
                onClick: ({ key }) => {
                  setEdit({ entry: saved, action: key as keyof typeof actions })
                  rename(key === 'duplicate' ? label + ' (2)' : label)
                },
              }}
            >
              <Button type="text" size="small" aria-label={label + ' …'}>
                •••
              </Button>
            </Dropdown>
          )}
        </div>
      </article>
    )
  }
  return (
    <div className="block-library">
      <Input.Search
        allowClear
        placeholder={t`Search`}
        value={query}
        onChange={(e) => search(e.target.value)}
      />
      {all.length > 0 && (
        <>
          <h4>{t`Saved blocks`}</h4>
          <Select
            className="w-full"
            value={type}
            onChange={filter}
            options={[
              { value: 'all', label: t`All` },
              ...Array.from(new Set(all.map((item) => item.block.type))).map((value) => ({
                value,
                label: Block.from({ type: value, id: 'preview', attributes: {} } as EmailBlock).getLabel(),
              })),
            ]}
          />
          {items.length === 0 && <p>{t`No results`}</p>}
          {items.map((saved) => tile({ type: saved.block.type, saved }, saved.name))}
        </>
      )}
      <h4>{t`Basic blocks`}</h4>
      <div className="basic-tiles">
        {basics
          .filter((type) => !hidden?.includes(type) && EmailBlockFactory.hasBlockType(type))
          .map((type) => {
            const meta = Block.from({ type, id: 'preview', attributes: {} } as EmailBlock)
            return matches(meta.getLabel()) ? tile({ type }, meta.getLabel(), meta.getIcon()) : null
          })}
      </div>
      {edit && (
        <Modal
          title={actions[edit.action]}
          open
          confirmLoading={busy}
          onOk={finish}
          onCancel={() => setEdit(undefined)}
          okButtonProps={{
            danger: edit.action === 'delete',
            disabled: !name.trim() || new TextEncoder().encode(name).length > 255,
          }}
        >
          {edit.action === 'rename' || edit.action === 'duplicate' ? (
            <Input
              aria-label={t`Block Name`}
              value={name}
              onChange={(e) => rename(e.target.value)}
              onPressEnter={finish}
            />
          ) : (
            <>
              <strong>{edit.entry.name}</strong>
              <p>{t`Templates already using this block will stay unchanged.`}</p>
            </>
          )}
        </Modal>
      )}
    </div>
  )
}
