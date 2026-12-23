import { useState } from 'react'
import { App, Button, Modal, Select, Space, Alert } from 'antd'
import { useLingui } from '@lingui/react/macro'
import { useQueryClient } from '@tanstack/react-query'
import type { Workspace } from '../../services/api/types'
import { broadcastApi, type Broadcast } from '../../services/api/broadcast'

export function SenderChoice({
  workspace,
  value,
  onChange,
}: {
  workspace: Workspace
  value?: string
  onChange?: (s?: string) => void
}) {
  const { t } = useLingui()
  const options =
    workspace.integrations
      ?.find((i) => i.id === workspace.settings.marketing_email_provider_id)
      ?.email_provider?.senders?.map((s) => ({
        value: s.id,
        label: s.name + ' <' + s.email + '>',
      })) || []
  const missing = value && !options.some((o) => o.value === value)
  return (
    <Select
      aria-label={t`Sender`}
      style={{ width: '100%' }}
      value={value || ''}
      options={[
        { value: '', label: t`Use template sender` },
        ...options,
        ...(missing ? [{ value, label: t`Sender unavailable`, disabled: true }] : []),
      ]}
      status={missing ? 'error' : undefined}
      onChange={(v) => onChange?.(v || undefined)}
    />
  )
}

export function ChangeSender({
  workspace,
  broadcast,
}: {
  workspace: Workspace
  broadcast: Broadcast
}) {
  const { t } = useLingui()
  const { message } = App.useApp()
  const cache = useQueryClient()
  const [choices, edit] = useState<string[]>()
  const [busy, setBusy] = useState(false)
  const settings = broadcast.test_settings
  if (broadcast.completed_at || !settings?.variations?.length) return null
  async function save() {
    if (!choices) return
    setBusy(true)
    try {
      const variations = settings.variations.map(({ template_id, variation_name }, i) => ({
        template_id,
        variation_name,
        sender_id: choices[i] || undefined,
      }))
      await broadcastApi.update({
        workspace_id: workspace.id,
        id: broadcast.id,
        name: broadcast.name,
        audience: broadcast.audience,
        test_settings: { ...settings, variations },
      })
      edit(undefined)
      await cache.invalidateQueries({ queryKey: ['broadcasts', workspace.id] })
    } catch (e) {
      message.error(e instanceof Error ? e.message : t`Sender unavailable`)
    } finally {
      setBusy(false)
    }
  }
  return (
    <>
      <Button
        type="link"
        size="small"
        onClick={() => edit(settings.variations.map((v) => v.sender_id || ''))}
      >{t`Change sender`}</Button>
      {choices && (
        <Modal
          open
          title={t`Change sender`}
          onOk={save}
          okText={t`Save`}
          confirmLoading={busy}
          onCancel={() => edit(undefined)}
        >
          <Space direction="vertical" style={{ width: '100%' }}>
            <Alert type="info" message={t`Queued messages keep their sender.`} />
            {settings.variations.map((v, i) =>
              broadcast.winning_template && v.template_id !== broadcast.winning_template ? null : (
                <div key={i}>
                  <div>{v.variation_name || v.template_id}</div>
                  <SenderChoice
                    workspace={workspace}
                    value={choices[i]}
                    onChange={(next) => edit(choices.map((s, j) => (j === i ? next || '' : s)))}
                  />
                </div>
              ),
            )}
          </Space>
        </Modal>
      )}
    </>
  )
}
