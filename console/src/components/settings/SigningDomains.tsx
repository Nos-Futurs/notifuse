import { useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { useLingui } from '@lingui/react/macro'
import {
  Alert,
  Button,
  Card,
  Form,
  Input,
  Popconfirm,
  Space,
  Tag,
  Typography,
  App
} from 'antd'
import { api } from '../../services/api/client'
import { workspaceService, type Workspace } from '../../services/api/workspace'
import { TrackingFields } from './TrackingFields'

type Domain = {
  domain: string
  selector: string
  status: string
  dns_record: { name: string; value: string }
  used_by: { integration_name: string }[]
}
export function SigningDomains({
  workspace,
  onSave
}: {
  workspace: Workspace
  onSave: (w: Workspace) => Promise<void>
}) {
  const { t } = useLingui()
  const { message } = App.useApp()
  const id = workspace.id
  const [busy, setBusy] = useState(false)
  const [form] = Form.useForm()
  const domains = useQuery({
    queryKey: ['dkim', id],
    queryFn: () =>
      api.get<{ domains: Domain[] }>(
        '/api/workspaces.listDKIMDomains?workspace_id=' + encodeURIComponent(id)
      ),
    retry: false
  })
  async function change(op: string, domain: string) {
    setBusy(true)
    try {
      const result = await api.post<{ check?: { result: string } }>(
        '/api/workspaces.' + op,
        { workspace_id: id, domain }
      )
      if (result.check && result.check.result !== 'ok')
        message.warning(t`Check the TXT record and try again.`)
      if (op === 'createDKIMDomain') form.resetFields()
      await domains.refetch()
    } catch (err) {
      message.error((err as Error).message)
    } finally {
      setBusy(false)
    }
  }
  async function save(values: {
    email_tracking: NonNullable<Workspace['settings']['email_tracking']>
  }) {
    setBusy(true)
    try {
      const policy = values.email_tracking
      await workspaceService.update({
        ...workspace,
        settings: {
          ...workspace.settings,
          email_tracking: policy,
          email_tracking_enabled: policy.opens_enabled || policy.clicks_enabled
        }
      })
      await onSave((await workspaceService.get(id)).workspace)
      message.success(t`Workspace settings updated successfully`)
    } catch {
      message.error(t`Failed to update workspace settings`)
    } finally {
      setBusy(false)
    }
  }
  const enabled = workspace.settings.email_tracking_enabled
  return (
    <>
      <Card className="!my-5" title="DKIM" loading={domains.isLoading}>
        <Typography.Paragraph>{t`Publish the TXT record for your sending domain to sign SMTP emails.`}</Typography.Paragraph>
        <Form
          form={form}
          layout="vertical"
          onFinish={({ domain }) => change('createDKIMDomain', domain)}
        >
          <Form.Item
            name="domain"
            label={t`Domain`}
            rules={[{ required: true }]}
          >
            <Input placeholder="example.org" />
          </Form.Item>
          <Button htmlType="submit" disabled={busy}>{t`Add`}</Button>
        </Form>
        {domains.isError && (
          <Alert type="error" title={(domains.error as Error).message} />
        )}
        {domains.data?.domains?.map((d) => (
          <section
            key={d.selector}
            className="border-t border-gray-200 mt-5 pt-4"
          >
            <Space wrap>
              <strong>{d.domain}</strong>
              <Tag
                color={
                  d.status === 'published'
                    ? 'green'
                    : d.status === 'mismatch'
                      ? 'red'
                      : 'orange'
                }
              >
                {d.status === 'published'
                  ? t`Published`
                  : d.status === 'pending'
                    ? t`Pending`
                    : t`Mismatch`}
              </Tag>
            </Space>
            {d.used_by?.length > 0 && (
              <div>{d.used_by.map((i) => i.integration_name).join(', ')}</div>
            )}
            <Typography.Paragraph className="font-mono break-all mt-3" copyable>
              {d.dns_record.name}
            </Typography.Paragraph>
            <Typography.Paragraph
              className="font-mono break-all text-xs p-3 bg-gray-50"
              copyable
            >
              {d.dns_record.value}
            </Typography.Paragraph>
            <Space wrap>
              <Button
                disabled={busy}
                onClick={() => change('verifyDKIMDomain', d.domain)}
              >{t`Check`}</Button>
              <Popconfirm
                title={t`Replace this key and stop signing until the new TXT record is published?`}
                onConfirm={() => change('regenerateDKIMKey', d.domain)}
              >
                <Button disabled={busy}>{t`Regenerate`}</Button>
              </Popconfirm>
              <Popconfirm
                title={t`Delete this key and stop signing for this domain?`}
                onConfirm={() => change('deleteDKIMDomain', d.domain)}
              >
                <Button danger disabled={busy}>{t`Delete`}</Button>
              </Popconfirm>
            </Space>
          </section>
        ))}
      </Card>
      <Card title={t`Email tracking`}>
        <Form
          layout="vertical"
          initialValues={{
            email_tracking: workspace.settings.email_tracking ?? {
              opens_enabled: enabled,
              clicks_enabled: enabled,
              unknown_consent: 'track'
            }
          }}
          onFinish={save}
        >
          <TrackingFields />
          <Button
            type="primary"
            loading={busy}
            htmlType="submit"
          >{t`Save Changes`}</Button>
        </Form>
      </Card>
    </>
  )
}
