import { useQuery, useQueryClient } from '@tanstack/react-query'
import {
  Drawer,
  Typography,
  Space,
  Tooltip,
  Button,
  message,
  Popconfirm,
  Card,
  Statistic,
  Row,
  Col,
  Spin,
  Segmented,
  Descriptions,
  Divider,
} from 'antd'
import { listMessages } from '../services/api/messages_history'
import { Link, useNavigate, useSearch, useParams } from '@tanstack/react-router'
import { useLingui } from '@lingui/react/macro'
import {
  transactionalNotificationsApi,
  TransactionalNotification,
} from '../services/api/transactional_notifications'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import {
  faPenToSquare,
  faTrashCan,
  faPaperPlane,
  faEye,
  faCircleCheck,
  faCircleXmark,
} from '@fortawesome/free-regular-svg-icons'
import { faTerminal, faTriangleExclamation } from '@fortawesome/free-solid-svg-icons'
import UpsertTransactionalNotificationDrawer from '../components/transactional/UpsertTransactionalNotificationDrawer'
import { useState } from 'react'
import dayjs from '../lib/dayjs'
import { useAuth, useWorkspacePermissions } from '../contexts/AuthContext'
import SendTemplateModal from '../components/templates/SendTemplateModal'
import TemplatePreviewDrawer from '../components/templates/TemplatePreviewDrawer'
import { templatesApi } from '../services/api/template'
import { Workspace, UserPermissions } from '../services/api/types'
import { ApiCommandModal } from '../components/transactional/ApiCommandModal'
import { analyticsService } from '../services/api/analytics'

const { Title, Paragraph } = Typography

// Helper function to get integration icon
const getIntegrationIcon = (integrationType: string) => {
  switch (integrationType) {
    case 'supabase':
      return <img src="/console/supabase.png" alt="Supabase" className="h-3" />
    default:
      return <FontAwesomeIcon icon={faTerminal} className="text-gray-600" />
  }
}

// Helper for rate calculation
const getRate = (numerator: number, denominator: number) => {
  if (denominator === 0) return '-'
  const percentage = (numerator / denominator) * 100
  if (percentage === 0 || percentage >= 10) return `${Math.round(percentage)}%`
  return `${percentage.toFixed(1)}%`
}

// Template preview component
const TemplatePreview: React.FC<{ templateId: string; workspace: Workspace }> = ({
  templateId,
  workspace,
}) => {
  const { t } = useLingui()
  const { data: templateData } = useQuery({
    queryKey: ['template', workspace.id, templateId],
    queryFn: () => templatesApi.get({ workspace_id: workspace.id, id: templateId }),
    enabled: !!workspace.id && !!templateId,
  })

  if (!templateData?.template) {
    return null
  }

  return (
    <TemplatePreviewDrawer record={templateData.template} workspace={workspace}>
      <Tooltip title={t`Preview template`}>
        <Button type="text" size="small" className="ml-2">
          <FontAwesomeIcon icon={faEye} style={{ opacity: 0.7 }} />
        </Button>
      </Tooltip>
    </TemplatePreviewDrawer>
  )
}

// Stats type
interface NotificationStats {
  sent: number
  delivered: number
  failed: number
  opened: string
  clicked: string
  latest: string
  bounced: number
}

// Card component for each transactional notification
const TransactionalNotificationCard: React.FC<{
  notification: TransactionalNotification
  workspace: Workspace
  // null, not undefined: useWorkspacePermissions reports "not loaded / no permissions" as null,
  // and this card is the only consumer of that value, so the boundary keeps the hook's shape.
  permissions: UserPermissions | null
  stats: NotificationStats
  isLoadingStats: boolean
  onDelete: (n: TransactionalNotification) => void
  onTest: (n: TransactionalNotification) => void
  onShowApi: (n: TransactionalNotification) => void
}> = ({
  notification,
  workspace,
  permissions,
  stats,
  isLoadingStats,
  onDelete,
  onTest,
  onShowApi,
}) => {
  const { t } = useLingui()
  const integration = workspace.integrations?.find((i) => i.id === notification.integration_id)
  const canDelete = permissions?.transactional?.write && !notification.integration_id
  const canWrite = permissions?.transactional?.write
  const canEdit = canWrite && (permissions?.templates?.read || !!notification.integration_id)

  return (
    <Card
      className="!mb-6"
      styles={{ header: { paddingInline: 12 }, body: { padding: 16 } }}
      title={
        <Space size="small" style={{ maxWidth: '100%' }}>
          {integration && (
            <Tooltip title={t`Managed by ${integration.name} (${integration.type} integration)`}>
              {getIntegrationIcon(integration.type)}
            </Tooltip>
          )}
          <Link
            to="/console/workspace/$workspaceId/transactional-notifications"
            params={{ workspaceId: workspace.id }}
            search={{ detail: notification.id }}
          >
            {notification.name}
          </Link>
        </Space>
      }
      extra={
        <Space size={0}>
          {canDelete && (
            <Popconfirm
              title={t`Delete the notification?`}
              description={t`This cannot be undone.`}
              onConfirm={() => onDelete(notification)}
              okText={t`Yes, Delete`}
              cancelText={t`Cancel`}
            >
              <Button type="text" size="small">
                <FontAwesomeIcon icon={faTrashCan} style={{ opacity: 0.7 }} />
              </Button>
            </Popconfirm>
          )}
          {canWrite && (
            <Tooltip title={canEdit ? t`Edit` : t`Templates read required`}>
              <span>
                <UpsertTransactionalNotificationDrawer
                  workspace={workspace}
                  notification={notification}
                  buttonContent={<FontAwesomeIcon icon={faPenToSquare} style={{ opacity: 0.7 }} />}
                  buttonProps={{ type: 'text', size: 'small', disabled: !canEdit }}
                />
              </span>
            </Tooltip>
          )}
          {permissions?.templates?.read && notification.channels?.email?.template_id && (
            <TemplatePreview
              templateId={notification.channels.email.template_id}
              workspace={workspace}
            />
          )}
          {canWrite && permissions?.templates?.read && (
            <Tooltip title={t`Test`}>
              <Button type="text" size="small" onClick={() => onTest(notification)}>
                <FontAwesomeIcon icon={faPaperPlane} style={{ opacity: 0.7 }} />
              </Button>
            </Tooltip>
          )}
          <Tooltip title={t`API Command`}>
            <Button type="text" size="small" onClick={() => onShowApi(notification)}>
              <FontAwesomeIcon icon={faTerminal} style={{ opacity: 0.7 }} />
            </Button>
          </Tooltip>
        </Space>
      }
    >
      {permissions?.message_history?.read && (
        <>
          <Row gutter={[16, 16]}>
            <Col xs={12} sm={6}>
              <Statistic
                title={
                  <Space className="font-medium">
                    <FontAwesomeIcon
                      icon={faPaperPlane}
                      style={{ opacity: 0.7 }}
                      className="text-blue-500"
                    />{' '}
                    {t`Sent`}
                  </Space>
                }
                value={isLoadingStats ? '-' : stats.sent}
                styles={{ content: { fontSize: '16px' } }}
                prefix={isLoadingStats ? <Spin size="small" /> : undefined}
              />
            </Col>
            <Col xs={12} sm={6}>
              <Statistic
                title={
                  <Space className="font-medium">
                    <FontAwesomeIcon
                      icon={faCircleCheck}
                      style={{ opacity: 0.7 }}
                      className="text-green-500"
                    />{' '}
                    {t`Delivered`}
                  </Space>
                }
                value={isLoadingStats ? '-' : getRate(stats.delivered, stats.sent)}
                styles={{ content: { fontSize: '16px' } }}
                prefix={isLoadingStats ? <Spin size="small" /> : undefined}
              />
            </Col>
            <Col xs={12} sm={6}>
              <Statistic
                title={
                  <Space className="font-medium">
                    <FontAwesomeIcon
                      icon={faCircleXmark}
                      style={{ opacity: 0.7 }}
                      className="text-red-500"
                    />{' '}
                    {t`Failed`}
                  </Space>
                }
                value={isLoadingStats ? '-' : stats.failed}
                styles={{ content: { fontSize: '16px' } }}
                prefix={isLoadingStats ? <Spin size="small" /> : undefined}
              />
            </Col>
            <Col xs={12} sm={6}>
              <Statistic
                title={
                  <Space className="font-medium">
                    <FontAwesomeIcon
                      icon={faTriangleExclamation}
                      style={{ opacity: 0.7 }}
                      className="text-orange-500"
                    />{' '}
                    {t`Bounced`}
                  </Space>
                }
                value={isLoadingStats ? '-' : stats.bounced}
                styles={{ content: { fontSize: '16px' } }}
                prefix={isLoadingStats ? <Spin size="small" /> : undefined}
              />
            </Col>
          </Row>

          <Divider />
          <Descriptions size="small" column={{ xs: 1, sm: 2, md: 3 }}>
            <Descriptions.Item label={t`Open Rate`}>{stats.opened}</Descriptions.Item>
            <Descriptions.Item label={t`Click Rate`}>{stats.clicked}</Descriptions.Item>
            <Descriptions.Item label={t`Last sent`}>{stats.latest}</Descriptions.Item>
          </Descriptions>
        </>
      )}

      <Descriptions size="small" column={{ xs: 1, sm: 2 }}>
        <Descriptions.Item label={t`ID`}>{notification.id}</Descriptions.Item>
        {notification.description && (
          <Descriptions.Item label={t`Description`}>{notification.description}</Descriptions.Item>
        )}
      </Descriptions>
    </Card>
  )
}

export function TransactionalNotificationsPage() {
  const { t } = useLingui()
  const { workspaceId } = useParams({ strict: false })
  const { workspaces } = useAuth()
  const { permissions } = useWorkspacePermissions(workspaceId as string)
  const queryClient = useQueryClient()

  // Find the current workspace from the workspaces array
  const currentWorkspace = workspaces.find((workspace) => workspace.id === workspaceId)

  const [testModalOpen, setTestModalOpen] = useState(false)
  const [apiModalOpen, setApiModalOpen] = useState(false)
  const [currentApiNotification, setCurrentApiNotification] =
    useState<TransactionalNotification | null>(null)
  const [notificationToTest, setNotificationToTest] = useState<TransactionalNotification | null>(
    null,
  )
  const [statsPeriod, setStatsPeriod] = useState<'7D' | '30D' | '60D'>('30D')

  // Fetch notifications
  const {
    data: notificationsData,
    isLoading: isLoadingNotifications,
    error: notificationsError,
  } = useQuery({
    queryKey: ['transactional-notifications', workspaceId],
    queryFn: () =>
      transactionalNotificationsApi.list({
        workspace_id: workspaceId as string,
      }),
    enabled: !!workspaceId,
  })

  // Get days from period
  const periodDays = statsPeriod === '7D' ? 7 : statsPeriod === '30D' ? 30 : 60

  const { detail } = useSearch({ strict: false }) as { detail?: string }
  const navigate = useNavigate({
    from: '/console/workspace/$workspaceId/transactional-notifications',
  })
  const readStats = !!workspaceId && !!permissions?.message_history?.read
  const zone = currentWorkspace?.settings?.timezone || 'UTC'
  const today = dayjs().tz(zone)
  const start = today.subtract(periodDays - 1, 'day').format('YYYY-MM-DD')
  const last = useQuery({
    queryKey: ['last-transactional', workspaceId],
    enabled: readStats,
    queryFn: () =>
      analyticsService.query(
        {
          schema: 'message_history',
          dimensions: ['transactional_notification_id'],
          measures: ['last_sent_at'],
          filters: [{ member: 'transactional_notification_id', operator: 'set', values: [] }],
        },
        workspaceId!,
      ),
  })
  const { data: statsData, isLoading: isLoadingStats } = useQuery({
    queryKey: ['transactional-stats', workspaceId, statsPeriod, start, zone],
    queryFn: () =>
      analyticsService.query(
        {
          schema: 'message_history',
          measures: [
            'count_sent',
            'count_delivered',
            'count_failed',
            'count_bounced',
            'count_opened',
            'count_clicked',
            'count_tracked_opens',
            'count_tracked_clicks',
          ],
          dimensions: ['transactional_notification_id'],
          filters: [
            { member: 'transactional_notification_id', operator: 'set', values: [] },
            {
              member: 'created_at',
              operator: 'gte',
              values: [dayjs.tz(start, zone).toISOString()],
            },
          ],
        },
        workspaceId as string,
      ),
    enabled: readStats,
  })

  // Helper to get stats for a notification
  const getStatsForNotification = (notificationId: string): NotificationStats => {
    const row = statsData?.data?.find((d) => d.transactional_notification_id === notificationId)
    const sentAt = last.data?.data?.find(
      (d) => d.transactional_notification_id === notificationId,
    )?.last_sent_at
    return {
      latest: typeof sentAt === 'string' ? dayjs(sentAt).tz(zone).format('lll') : '—',
      opened: getRate(Number(row?.count_opened || 0), Number(row?.count_tracked_opens || 0)),
      clicked: getRate(Number(row?.count_clicked || 0), Number(row?.count_tracked_clicks || 0)),
      sent: Number(row?.count_sent || 0),
      delivered: Number(row?.count_delivered || 0),
      failed: Number(row?.count_failed || 0),
      bounced: Number(row?.count_bounced || 0),
    }
  }

  const handleDeleteNotification = async (notification: TransactionalNotification) => {
    try {
      await transactionalNotificationsApi.delete({
        workspace_id: workspaceId as string,
        id: notification.id,
      })

      message.success(t`Transactional notification deleted successfully`)

      // Refresh the list
      queryClient.invalidateQueries({ queryKey: ['transactional-notifications', workspaceId] })
    } catch (error) {
      console.error('Failed to delete notification:', error)
      message.error(t`Failed to delete notification`)
    }
  }

  const handleTestNotification = (notification: TransactionalNotification) => {
    setNotificationToTest(notification)
    setTestModalOpen(true)
  }

  const handleShowApiModal = (notification: TransactionalNotification) => {
    setCurrentApiNotification(notification)
    setApiModalOpen(true)
  }

  if (notificationsError) {
    return (
      <div>
        <Title level={4}>{t`Error loading data`}</Title>
        <Paragraph type="danger">{(notificationsError as Error)?.message}</Paragraph>
      </div>
    )
  }

  const notifications = notificationsData?.notifications || []
  const selected = notifications.find((n) => n.id === detail)
  const hasNotifications = notifications.length > 0

  if (!currentWorkspace) {
    return <div>{t`Loading...`}</div>
  }

  return (
    <div className="p-6">
      <div className="flex flex-wrap gap-3 justify-between items-center mb-6">
        <div className="text-2xl font-medium">{t`Transactional Notifications`}</div>
        {currentWorkspace && hasNotifications && (
          <Space wrap size="middle">
            {readStats && (
              <Segmented
                options={['7D', '30D', '60D']}
                value={statsPeriod}
                onChange={(value) => setStatsPeriod(value as '7D' | '30D' | '60D')}
              />
            )}
            <Tooltip
              title={
                !permissions?.transactional?.write
                  ? t`You don't have write permission for transactional notifications`
                  : !permissions?.templates?.read
                    ? t`Templates read required`
                    : undefined
              }
            >
              <div>
                <UpsertTransactionalNotificationDrawer
                  workspace={currentWorkspace}
                  buttonContent={t`Create Notification`}
                  buttonProps={{
                    type: 'primary',
                    disabled: !permissions?.transactional?.write || !permissions?.templates?.read,
                  }}
                />
              </div>
            </Tooltip>
          </Space>
        )}
      </div>

      {isLoadingNotifications ? (
        <div>
          {[1, 2, 3].map((key) => (
            <Card
              key={key}
              loading
              className="!mb-6"
              styles={{ header: { paddingInline: 12 }, body: { padding: 16 } }}
            />
          ))}
        </div>
      ) : hasNotifications ? (
        <div>
          {notifications.map((notification) => (
            <TransactionalNotificationCard
              key={notification.id}
              notification={notification}
              workspace={currentWorkspace}
              permissions={permissions}
              stats={getStatsForNotification(notification.id)}
              isLoadingStats={isLoadingStats || !statsData}
              onDelete={handleDeleteNotification}
              onTest={handleTestNotification}
              onShowApi={handleShowApiModal}
            />
          ))}
        </div>
      ) : (
        <div className="text-center py-12">
          <Title level={4} type="secondary">
            {t`No transactional notifications found`}
          </Title>
          <Paragraph type="secondary">{t`Create your first notification to get started`}</Paragraph>
          <div className="mt-4">
            {currentWorkspace && (
              <Tooltip
                title={
                  !permissions?.transactional?.write
                    ? t`You don't have write permission for transactional notifications`
                    : !permissions?.templates?.read
                      ? t`Templates read required`
                      : undefined
                }
              >
                <div>
                  <UpsertTransactionalNotificationDrawer
                    workspace={currentWorkspace}
                    buttonContent={t`Create Notification`}
                    buttonProps={{
                      type: 'primary',
                      disabled: !permissions?.transactional?.write || !permissions?.templates?.read,
                    }}
                  />
                </div>
              </Tooltip>
            )}
          </div>
        </div>
      )}

      {selected && (
        <Drawer
          open
          title={selected.name}
          onClose={() => navigate({ replace: true, search: {} })}
          size={620}
        >
          <Space wrap>
            <Button onClick={() => handleShowApiModal(selected)}>{t`API Command`}</Button>
            {permissions?.templates?.read && selected.channels?.email?.template_id && (
              <TemplatePreview
                workspace={currentWorkspace}
                templateId={selected.channels.email.template_id}
              />
            )}
            {readStats && (
              <a
                href={
                  '/console/workspace/' +
                  encodeURIComponent(currentWorkspace.id) +
                  '/logs?' +
                  new URLSearchParams({
                    tab: 'messages',
                    transactional_notification_id: selected.id,
                  })
                }
              >{t`Message History`}</a>
            )}
          </Space>
          {readStats && (
            <Dispatches
              workspace={currentWorkspace}
              id={selected.id}
              days={periodDays}
              start={start}
              zone={zone}
            />
          )}
        </Drawer>
      )}
      <ApiCommandModal
        open={apiModalOpen}
        onClose={() => setApiModalOpen(false)}
        notification={currentApiNotification}
        workspaceId={workspaceId as string}
      />

      {/* Use SendTemplateModal for testing */}
      {notificationToTest?.channels?.email?.template_id && (
        <SendTemplateModal
          isOpen={testModalOpen}
          onClose={() => setTestModalOpen(false)}
          template={{
            id: notificationToTest.channels.email.template_id,
            name: notificationToTest.name,
            version: 0,
            category: 'transactional',
            channel: 'email',
            created_at: '',
            updated_at: '',
          }}
          workspace={currentWorkspace || null}
          canReadLists={permissions?.lists?.read}
          withCCAndBCC={permissions?.contacts?.read}
        />
      )}
    </div>
  )
}

function Dispatches({
  workspace,
  id,
  days,
  start,
  zone,
}: {
  workspace: Workspace
  id: string
  days: number
  start: string
  zone: string
}) {
  const { t } = useLingui()
  const daily = useQuery({
    queryKey: ['notification-days', workspace.id, id, start, zone],
    queryFn: () =>
      analyticsService.query(
        {
          schema: 'message_history',
          measures: ['count_sent'],
          dimensions: [],
          timezone: zone,
          timeDimensions: [{ dimension: 'sent_at', granularity: 'day' }],
          filters: [
            { member: 'transactional_notification_id', operator: 'equals', values: [id] },
            { member: 'sent_at', operator: 'gte', values: [dayjs.tz(start, zone).toISOString()] },
          ],
        },
        workspace.id,
      ),
  })
  const recent = useQuery({
    queryKey: ['notification-recent', workspace.id, id],
    queryFn: () =>
      listMessages(workspace.id, {
        transactional_notification_id: id,
        is_sent: true,
        order_by: 'sent_at',
        order: 'desc',
        limit: 8,
      }),
  })
  const totals = new Map(
    daily.data?.data?.map((row) => [String(row.sent_at_day).slice(0, 10), Number(row.count_sent)]),
  )
  const series = Array.from({ length: days }, (_, index) => {
    const date = dayjs.utc(start).add(index, 'day').format('YYYY-MM-DD')
    return { date, n: totals.get(date) ?? 0 }
  })
  const peak = Math.max(1, ...series.map((d) => d.n))
  return (
    <>
      <Divider />
      <Title level={5}>{t`Sends per day`}</Title>
      {daily.isLoading ? (
        <Spin />
      ) : daily.isError ? (
        t`Error loading data`
      ) : (
        <>
          <div aria-hidden className="flex items-end gap-px border-b border-gray-200 h-32">
            {series.map((d) => (
              <Tooltip key={d.date} title={d.date + ' · ' + d.n}>
                <div className="flex-1 h-full flex items-end">
                  <div
                    className="w-full rounded-t-sm"
                    style={{
                      background: 'var(--ant-color-primary,#675cf5)',
                      height: (100 * d.n) / peak + '%',
                    }}
                  />
                </div>
              </Tooltip>
            ))}
          </div>
          <div className="flex justify-between text-xs text-gray-500 mt-1">
            <span>{start}</span>
            <span>{series[days - 1].date}</span>
          </div>
          <table className="sr-only">
            <caption>{t`Sends per day`}</caption>
            <thead>
              <tr>
                <th>{t`Date`}</th>
                <th>{t`Sent`}</th>
              </tr>
            </thead>
            <tbody>
              {series.map((d) => (
                <tr key={d.date}>
                  <th scope="row">{d.date}</th>
                  <td>{d.n}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </>
      )}
      <Divider />
      <Title level={5}>{t`Latest sends`}</Title>
      {recent.isLoading ? (
        <Spin />
      ) : recent.isError ? (
        t`Error loading data`
      ) : recent.data?.messages?.length ? (
        recent.data.messages.map((m) => (
          <div
            key={m.id}
            className="flex flex-wrap gap-2 justify-between py-2 border-b border-gray-100"
          >
            <a
              className="break-all"
              href={
                '/console/workspace/' +
                encodeURIComponent(workspace.id) +
                '/logs?tab=messages&id=' +
                encodeURIComponent(m.id)
              }
            >
              {m.contact_email}
            </a>
            <time dateTime={m.sent_at}>{dayjs(m.sent_at).tz(zone).format('lll')}</time>
          </div>
        ))
      ) : (
        '—'
      )}
    </>
  )
}
