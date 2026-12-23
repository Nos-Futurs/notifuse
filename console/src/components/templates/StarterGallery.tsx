import { useState } from 'react'
import { Button, Modal, Select, Space, Alert } from 'antd'
import { useLingui } from '@lingui/react/macro'
import { AppstoreOutlined } from '@ant-design/icons'
import type { Workspace } from '../../services/api/workspace'
import { templatesApi, type Template } from '../../services/api/template'
import { starters, type Starter } from './starters'
import './StarterGallery.css'

type Props = {
  workspace: Workspace
  category?: string
  onChoose: (selection: Starter | Template) => void
  dirty: () => boolean
}

export function StarterGallery({ workspace, category, onChoose, dirty }: Props) {
  const { t } = useLingui()
  const [open, setOpen] = useState(false)
  const [items, setItems] = useState<Template[]>([])
  const [error, setError] = useState(false)
  const [busy, setBusy] = useState(false)
  const [modal, holder] = Modal.useModal()
  function pick(selection: Starter | Template) {
    function apply() {
      onChoose(selection)
      setOpen(false)
    }
    if (!dirty()) apply()
    else modal.confirm({ title: t`Replace current content?`, onOk: apply })
  }
  async function show() {
    setOpen(true)
    setError(false)
    setBusy(true)
    try {
      const response = await templatesApi.list({
        workspace_id: workspace.id,
        category,
        channel: 'email',
      })
      setItems(response.templates || [])
    } catch {
      setError(true)
    } finally {
      setBusy(false)
    }
  }
  async function copy(id: string) {
    setBusy(true)
    setError(false)
    try {
      const { template } = await templatesApi.get({ workspace_id: workspace.id, id })
      if (!template.email) throw new Error()
      pick(template)
    } catch {
      setError(true)
    } finally {
      setBusy(false)
    }
  }
  return (
    <div className="mb-5">
      {holder}
      <Button icon={<AppstoreOutlined />} onClick={show}>{t`Template gallery`}</Button>
      <Modal
        title={t`Template gallery`}
        open={open}
        onCancel={() => setOpen(false)}
        width={950}
        footer={null}
        styles={{ body: { maxHeight: '72vh', overflowY: 'auto', padding: 4 } }}
      >
        <Space direction="vertical" className="w-full mb-4">
          <Select
            showSearch
            optionFilterProp="label"
            placeholder={t`Start from an existing template`}
            style={{ width: '100%' }}
            value={null}
            onChange={copy}
            loading={busy}
            options={items.map((x) => ({ value: x.id, label: x.name }))}
          />
          {error && <Alert type="warning" message={t`Could not load templates`} />}
        </Space>
        <div className="starter-grid">
          {starters(workspace)
            .filter((s) => !category || s.id === 'simple' || category === s.category)
            .map((s) => (
              <button
                key={s.id}
                type="button"
                className="starter-option"
                onClick={() => pick(s)}
                aria-label={s.title}
              >
                <span aria-hidden style={{ borderTopColor: s.color }} className="starter-sheet">
                  <strong style={{ color: s.color }}>{workspace.name}</strong>
                  <b>{s.title}</b>
                  <span>{s.body}</span>
                  {s.action && (
                    <span className="starter-link" style={{ background: s.color }}>
                      {s.action}
                    </span>
                  )}
                </span>
                <strong>{s.title}</strong>
              </button>
            ))}
        </div>
      </Modal>
    </div>
  )
}
