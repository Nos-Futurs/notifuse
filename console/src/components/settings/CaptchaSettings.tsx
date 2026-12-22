import { App, Button, Form, Input, Switch, Typography } from 'antd'
import { useState } from 'react'
import { useLingui } from '@lingui/react/macro'
import { workspaceService, type Workspace } from '../../services/api/workspace'
import { SettingsSectionHeader } from './SettingsSectionHeader'

type Values = { enabled: boolean; site_key: string; secret?: string }

export function CaptchaSettings({
  workspace,
  onSaved
}: {
  workspace: Workspace
  onSaved: (w: Workspace) => void
}) {
  const { t } = useLingui()
  const { message } = App.useApp()
  const [form] = Form.useForm<Values>()
  const [busy, setBusy] = useState(false)
  const current = workspace.settings.captcha
  const site = Form.useWatch('site_key', form) ?? current?.site_key ?? ''
  const enabled = Form.useWatch('enabled', form)
  const endpoint = (
    workspace.settings.custom_endpoint_url ||
    window.API_ENDPOINT ||
    location.origin
  ).replace(/\/+$/, '')
  const tag = `<script defer src="${endpoint}/signup.js" data-workspace="${workspace.id}" data-sitekey="${site}"></script>`
  async function save(values: Values) {
    setBusy(true)
    try {
      await workspaceService.update({
        ...workspace,
        settings: { ...workspace.settings, captcha_update: values }
      })
      form.resetFields(['secret'])
      onSaved((await workspaceService.get(workspace.id)).workspace)
      message.success(t`Workspace settings updated successfully`)
    } catch {
      message.error(t`Failed to update workspace settings`)
    } finally {
      setBusy(false)
    }
  }
  return (
    <section className="max-w-2xl">
      <SettingsSectionHeader
        title={t`Captcha`}
        description={t`Protect public sign-up forms with Cloudflare Turnstile. Blog forms are protected automatically.`}
      />
      <Form
        form={form}
        layout="vertical"
        initialValues={current ?? { enabled: false, site_key: '' }}
        onFinish={save}
      >
        <Form.Item
          name="site_key"
          label={t`Site key`}
          rules={[
            { required: !!enabled },
            { pattern: /^[a-zA-Z0-9_-]{1,128}$/ }
          ]}
        >
          <Input autoComplete="off" maxLength={128} />
        </Form.Item>
        <Form.Item
          name="secret"
          label={t`Secret key`}
          rules={[
            {
              required:
                !!enabled && (!current?.site_key || current.site_key !== site)
            }
          ]}
        >
          <Input.Password autoComplete="new-password" maxLength={512} />
        </Form.Item>
        {/^[a-zA-Z0-9_-]{1,128}$/.test(site) && (
          <>
            <Typography.Paragraph>{t`Before enabling, add this script to external pages that submit sign-ups using fetch.`}</Typography.Paragraph>
            <Typography.Paragraph
              className="break-all rounded bg-gray-50 p-3 font-mono text-xs"
              copyable={{ text: tag }}
            >
              {tag}
            </Typography.Paragraph>
          </>
        )}
        <Form.Item
          name="enabled"
          valuePropName="checked"
          label={t`Enable captcha`}
        >
          <Switch />
        </Form.Item>
        <Button
          type="primary"
          htmlType="submit"
          loading={busy}
        >{t`Save Changes`}</Button>
      </Form>
    </section>
  )
}
