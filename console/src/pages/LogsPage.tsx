import { useWorkspacePermissions } from '../contexts/AuthContext'
import { AuditTab } from '../components/messages/AuditTab'
import { Typography, Tabs, Spin } from 'antd'
import { useParams, useSearch } from '@tanstack/react-router'
import { useQueryClient } from '@tanstack/react-query'
import { useLingui } from '@lingui/react/macro'
import { MessageHistoryTab } from '../components/messages/MessageHistoryTab'
import { InboundWebhookEventsTab } from '../components/webhooks/InboundWebhookEventsTab'
import { OutgoingWebhooksTab } from '../components/webhooks/OutgoingWebhooksTab'

const { Text } = Typography

export function LogsPage() {
  const { workspaceId } = useParams({ strict: false })
  const search = useSearch({ strict: false }) as { tab?: string }
  const queryClient = useQueryClient()
  const { t } = useLingui()

  const { permissions, loading } = useWorkspacePermissions(workspaceId || '')
  if (loading) return <Spin />
  if (!workspaceId) {
    return <div>{t`Loading...`}</div>
  }

  const handleRefreshInboundWebhookEvents = () => {
    queryClient.invalidateQueries({ queryKey: ['inbound-webhook-events', workspaceId] })
  }

  const allowed: Record<string, boolean | undefined> = {
    messages: permissions?.message_history?.read,
    'incoming-webhooks': permissions?.webhook_events?.read,
    'outgoing-webhooks': permissions?.webhook_subscriptions?.read,
    audit: permissions?.audit_logs?.read
  }
  return (
    <div className="p-6">
      <div className="mb-6">
        <div className="text-2xl font-medium">{t`Logs`}</div>
        <Text type="secondary">{t`Monitor message delivery status and webhook events`}</Text>
      </div>

      <Tabs
        destroyOnHidden
        onChange={(tab) => {
          const url = new URL(window.location.href)
          url.search = new URLSearchParams({ tab }).toString()
          window.history.replaceState(window.history.state, '', url)
        }}
        defaultActiveKey={search.tab && allowed[search.tab] ? search.tab : undefined}
        items={[
          {
            key: 'messages',
            label: t`Message History`,
            children: <MessageHistoryTab workspaceId={workspaceId} canReadTemplates={!!permissions?.templates?.read} canReadBroadcasts={!!permissions?.broadcasts?.read} canReadLists={!!permissions?.lists?.read}/>
          },
          {
            key: 'incoming-webhooks',
            label: t`Incoming Webhooks`,
            children: (
              <InboundWebhookEventsTab
                workspaceId={workspaceId}
                onRefresh={handleRefreshInboundWebhookEvents}
              />
            )
          },
          {
            key: 'outgoing-webhooks',
            label: t`Outgoing Webhooks`,
            children: <OutgoingWebhooksTab workspaceId={workspaceId} />
          },
          {
            key: 'audit',
            label: t`Audit log`,
            children: (
              <AuditTab
                key={workspaceId}
                workspaceId={workspaceId}
                canWrite={!!permissions?.audit_logs?.write}
              />
            )
          }
        ].filter((tab) => allowed[tab.key])}
      />
    </div>
  )
}
