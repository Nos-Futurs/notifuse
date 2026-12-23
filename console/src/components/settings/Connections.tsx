import { App, Button, Card, Flex, Popconfirm, Space, Switch, Typography, Alert, Spin } from 'antd'
import { useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { useLingui } from '@lingui/react/macro'
import { api } from '../../services/api/client'
type Connection = { id: string; client_name: string; api_key_name: string; created_at: string }
export function Connections({ workspaceId }: { workspaceId: string }) {
  const { t } = useLingui()
  const { message } = App.useApp()
  const [busy, setBusy] = useState(false)
  const endpoint =
    (window.API_ENDPOINT?.trim() || window.location.origin).replace(/\/+$/, '') + '/mcp'
  const suffix = '?workspace_id=' + encodeURIComponent(workspaceId)
  const controls = useQuery({
    queryKey: ['mcp', workspaceId],
    queryFn: () =>
      api.get<{ disabled: boolean; available: boolean }>('/api/workspaces.getMCPSettings' + suffix),
  })
  const clients = useQuery({
    queryKey: ['connections', workspaceId],
    enabled: !!controls.data?.available,
    queryFn: () => api.get<{ grants: Connection[] }>('/api/oauth.listWorkspaceGrants' + suffix),
  })
  async function change(grant?: string) {
    setBusy(true)
    try {
      if (grant)
        await api.post('/api/oauth.revokeGrant', { workspace_id: workspaceId, grant_id: grant })
      else
        await api.post('/api/workspaces.setMCPSettings', {
          workspace_id: workspaceId,
          disabled: !controls.data?.disabled,
        })
      await Promise.all([controls.refetch(), clients.refetch()])
    } catch (e) {
      message.error(e instanceof Error ? e.message : t`Connection failed`)
    } finally {
      setBusy(false)
    }
  }
  if (controls.isLoading) return <Spin />
  if (!controls.data?.available)
    return <Alert type="warning" message={t`MCP is unavailable on this server.`} />
  return (
    <Space direction="vertical" size={18} style={{ width: '100%' }}>
      <Card
        title="MCP"
        extra={
          <Switch
            aria-label="MCP"
            loading={busy}
            checked={!controls.data.disabled}
            onChange={() => change()}
          />
        }
      >
        <Typography.Paragraph>{t`Connect an assistant with a workspace API key. It can read or change data and send email only as allowed by that key.`}</Typography.Paragraph>
        <Typography.Paragraph type="secondary">{t`Turning MCP off pauses all connections. Your API keys continue to work outside MCP.`}</Typography.Paragraph>
        <Typography.Text strong>{t`Server URL`}</Typography.Text>
        <Typography.Paragraph style={{ overflowWrap: 'anywhere' }} copyable>
          {endpoint}
        </Typography.Paragraph>
        <Typography.Text strong>{t`Workspace ID`}</Typography.Text>
        <Typography.Paragraph copyable>{workspaceId}</Typography.Paragraph>
      </Card>
      <Card title={t`Connected apps`}>
        {clients.isFetching ? (
          <Spin />
        ) : clients.isError ? (
          <Alert type="error" message={t`Connection failed`} />
        ) : !clients.data?.grants?.length ? (
          <Typography.Text type="secondary">{t`No connected apps`}</Typography.Text>
        ) : (
          clients.data.grants.map((g) => (
            <Flex
              wrap="wrap"
              align="center"
              justify="space-between"
              gap={12}
              key={g.id}
              style={{ marginBlock: 8 }}
            >
              <div style={{ overflowWrap: 'anywhere', minWidth: 0 }}>
                <Typography.Text strong>{g.client_name}</Typography.Text>
                <div>
                  {g.api_key_name} · {new Date(g.created_at).toLocaleDateString(document.documentElement.lang || undefined)}
                </div>
              </div>
              <Popconfirm
                title={t`Disconnect this app?`}
                okText={t`Disconnect`}
                onConfirm={() => change(g.id)}
              >
                <Button disabled={busy} danger>{t`Disconnect`}</Button>
              </Popconfirm>
            </Flex>
          ))
        )}
      </Card>
    </Space>
  )
}
