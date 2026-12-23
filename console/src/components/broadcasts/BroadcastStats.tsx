import { useQuery } from '@tanstack/react-query'
import React, { useEffect } from 'react'
import { Row, Col, Statistic, Space, Tooltip, Spin } from 'antd'
import { useLingui } from '@lingui/react/macro'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import {
  faPaperPlane,
  faCircleCheck,
  faEye,
  faCircleXmark,
  faFaceFrown
} from '@fortawesome/free-regular-svg-icons'
import { faArrowPointer, faTriangleExclamation, faBan } from '@fortawesome/free-solid-svg-icons'
import { getBroadcastStats } from '../../services/api/messages_history'
import { useWorkspacePermissions } from '../../contexts/AuthContext'
import { RecipientList } from './RecipientList'
import type { MessageDate } from '../../services/api/messages_history'
import type { Workspace } from '../../services/api/types'

export interface ProgressStats {
  remaining: number
  processed: number
  enqueuedCount: number
  sentCount: number
  failedCount: number
}

interface BroadcastStatsProps {
  workspaceId: string
  broadcastId: string
  workspace?: Workspace
  enqueuedCount?: number
  broadcastStatus?: string
  onStatsUpdate?: (stats: ProgressStats) => void
}

export function BroadcastStats({
  workspaceId,
  broadcastId,
  workspace,
  enqueuedCount,
  broadcastStatus,
  onStatsUpdate
}: BroadcastStatsProps) {
  const { t } = useLingui()
  const { permissions } = useWorkspacePermissions(workspaceId)
  const canRead = !!permissions?.message_history?.read
  const [selected, setSelected] = React.useState<MessageDate>()
  const labels = {
    created_at: t`All`,
    sent_at: t`Sent`,
    opened_at: t`Opened`,
    clicked_at: t`Clicked`,
    delivered_at: t`Delivered`,
    failed_at: t`Failed`,
    bounced_at: t`Bounced`,
    complained_at: t`Complained`,
    unsubscribed_at: t`Unsubscribed`
  }
  function metric(column: MessageDate, unavailable = false) {
    const disabled = unavailable || !canRead
    return {
      type: 'button' as const,
      disabled,
      'aria-pressed': selected === column,
      onClick: () => setSelected(selected === column ? undefined : column),
      className:
        'block w-full text-left rounded p-2 transition-colors ' +
        (disabled ? 'cursor-default' : 'cursor-pointer hover:bg-gray-50 ') +
        (unavailable ? ' opacity-50' : '') +
        (selected === column ? ' bg-violet-50 ring-1 ring-violet-300' : '')
    }
  }

  const { data, isLoading } = useQuery({
    queryKey: ['broadcast-stats', workspaceId, broadcastId],
    enabled:canRead,
    queryFn: async () => {
      return getBroadcastStats(workspaceId, broadcastId)
    },
    // Stop polling for terminal states where stats won't change.
    refetchInterval: broadcastStatus === 'cancelled' || broadcastStatus === 'failed' ? false : 5000
  })

  const stats = data?.stats || {
    total_sent: 0,
    total_delivered: 0,
    total_opened: 0,
    total_clicked: 0,
    total_failed: 0,
    total_bounced: 0,
    total_complained: 0,
    total_unsubscribed: 0
  }

  const opensBase = stats.tracked_opens ?? stats.total_sent
  const clicksBase = stats.tracked_clicks ?? stats.total_sent
  // Calculate remaining
  const processed = stats.total_sent + stats.total_failed
  const remaining = enqueuedCount ? Math.max(0, enqueuedCount - processed) : 0

  // Notify parent of stats changes using a ref to avoid re-renders
  const onStatsUpdateRef = React.useRef(onStatsUpdate)
  useEffect(() => {
    onStatsUpdateRef.current = onStatsUpdate
  })

  useEffect(() => {
    if (enqueuedCount !== undefined) {
      onStatsUpdateRef.current?.({
        remaining,
        processed,
        enqueuedCount,
        sentCount: stats.total_sent,
        failedCount: stats.total_failed
      })
    }
  }, [remaining, processed, enqueuedCount, stats.total_sent, stats.total_failed])

  // Check if marketing provider is SMTP
  const isSmtpProvider = (() => {
    if (!workspace?.settings?.marketing_email_provider_id) return false
    const marketingProviderId = workspace.settings.marketing_email_provider_id
    const integration = workspace.integrations?.find((i) => i.id === marketingProviderId)
    return integration?.email_provider?.kind === 'smtp'
  })()

  const getRate = (numerator: number, denominator: number) => {
    if (denominator === 0) return '-'
    const percentage = (numerator / denominator) * 100
    if (percentage === 0 || percentage >= 10) {
      return `${Math.round(percentage)}%`
    }
    return `${percentage.toFixed(1)}%`
  }

  // Formatter function for statistics that handles loading state
  const formatStat = (value: number | string) => {
    if (isLoading) {
      return <Spin size="small" />
    }
    return value
  }

  return (
    <>
      <Row gutter={[16, 16]} wrap>
        <Col xs={12} sm={6} xl={3}>
          <Tooltip title={t`${stats.total_sent} total emails sent - Click to view details`}>
            <button {...metric('sent_at')}>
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
                value={stats.total_sent}
                styles={{ content: { fontSize: '16px' } }}
                formatter={formatStat}
              />
            </button>
          </Tooltip>
        </Col>
        <Col xs={12} sm={6} xl={3}>
          <Tooltip
            title={
              isSmtpProvider
                ? t`SMTP provider doesn't support delivery webhooks, so delivery status cannot be tracked`
                : t`${stats.total_delivered} emails successfully delivered - Click to view details`
            }
          >
            <button {...metric('delivered_at', isSmtpProvider)}>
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
                value={isSmtpProvider ? '-' : getRate(stats.total_delivered, stats.total_sent)}
                styles={{ content: { fontSize: '16px' } }}
                formatter={formatStat}
              />
            </button>
          </Tooltip>
        </Col>
        <Col xs={12} sm={6} xl={3}>
          <Tooltip
            title={
              opensBase < stats.total_sent
                ? t`${stats.total_opened} opens out of ${opensBase} tracked emails`
                : t`${stats.total_opened} total opens - Click to view details`
            }
          >
            <button {...metric('opened_at')}>
              <Statistic
                title={
                  <Space className="font-medium">
                    <FontAwesomeIcon
                      icon={faEye}
                      style={{ opacity: 0.7 }}
                      className="text-purple-500"
                    />{' '}
                    {t`Opens`}
                  </Space>
                }
                value={getRate(stats.total_opened, opensBase)}
                styles={{ content: { fontSize: '16px' } }}
                formatter={formatStat}
              />
            </button>
          </Tooltip>
        </Col>
        <Col xs={12} sm={6} xl={3}>
          <Tooltip
            title={
              clicksBase < stats.total_sent
                ? t`${stats.total_clicked} clicks out of ${clicksBase} tracked emails`
                : t`${stats.total_clicked} total clicks - Click to view details`
            }
          >
            <button {...metric('clicked_at')}>
              <Statistic
                title={
                  <Space className="font-medium">
                    <FontAwesomeIcon
                      icon={faArrowPointer}
                      style={{ opacity: 0.7 }}
                      className="text-cyan-500 mr-1"
                    />{' '}
                    {t`Clicks`}
                  </Space>
                }
                value={getRate(stats.total_clicked, clicksBase)}
                styles={{ content: { fontSize: '16px' } }}
                formatter={formatStat}
              />
            </button>
          </Tooltip>
        </Col>
        <Col xs={12} sm={6} xl={3}>
          <Tooltip title={t`${stats.total_failed} emails failed to send - Click to view details`}>
            <button {...metric('failed_at')}>
              <Statistic
                title={
                  <Space className="font-medium">
                    <FontAwesomeIcon
                      icon={faCircleXmark}
                      style={{ opacity: 0.7 }}
                      className="text-orange-500"
                    />{' '}
                    {t`Failed`}
                  </Space>
                }
                value={getRate(stats.total_failed, processed)}
                styles={{ content: { fontSize: '16px' } }}
                formatter={formatStat}
              />
            </button>
          </Tooltip>
        </Col>
        <Col xs={12} sm={6} xl={3}>
          <Tooltip
            title={
              isSmtpProvider
                ? t`SMTP provider doesn't support bounce webhooks, so bounce status cannot be tracked`
                : t`${stats.total_bounced} emails bounced back - Click to view details`
            }
          >
            <button {...metric('bounced_at', isSmtpProvider)}>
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
                value={isSmtpProvider ? '-' : getRate(stats.total_bounced, stats.total_sent)}
                styles={{ content: { fontSize: '16px' } }}
                formatter={formatStat}
              />
            </button>
          </Tooltip>
        </Col>
        <Col xs={12} sm={6} xl={3}>
          <Tooltip
            title={
              isSmtpProvider
                ? t`SMTP provider doesn't support complaint webhooks, so spam complaints cannot be tracked`
                : t`${stats.total_complained} total complaints - Click to view details`
            }
          >
            <button {...metric('complained_at', isSmtpProvider)}>
              <Statistic
                title={
                  <Space className="font-medium">
                    <FontAwesomeIcon
                      icon={faFaceFrown}
                      style={{ opacity: 0.7 }}
                      className="text-orange-500"
                    />{' '}
                    {t`Complaints`}
                  </Space>
                }
                value={isSmtpProvider ? '-' : getRate(stats.total_complained, stats.total_sent)}
                styles={{ content: { fontSize: '16px' } }}
                formatter={formatStat}
              />
            </button>
          </Tooltip>
        </Col>
        <Col xs={12} sm={6} xl={3}>
          <Tooltip
            title={t`${stats.total_unsubscribed} total unsubscribes - Click to view details`}
          >
            <button {...metric('unsubscribed_at')}>
              <Statistic
                title={
                  <Space className="font-medium">
                    <FontAwesomeIcon
                      icon={faBan}
                      style={{ opacity: 0.7 }}
                      className="text-orange-500"
                    />{' '}
                    {t`Unsub.`}
                  </Space>
                }
                value={getRate(stats.total_unsubscribed, stats.total_sent)}
                styles={{ content: { fontSize: '16px' } }}
                formatter={formatStat}
              />
            </button>
          </Tooltip>
        </Col>
      </Row>
      {selected && canRead && (
        <RecipientList
          workspaceId={workspaceId}
          broadcastId={broadcastId}
          date={selected}
          label={labels[selected]}
          onClose={() => setSelected(undefined)}
        />
      )}
    </>
  )
}
