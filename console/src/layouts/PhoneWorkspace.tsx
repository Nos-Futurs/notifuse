import { useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { useLingui } from '@lingui/react/macro'
import { Button, Empty, Spin, Input } from 'antd'
import {
  AppstoreOutlined,
  SendOutlined,
  ContactsOutlined,
  MailOutlined,
  MenuOutlined,
  ReloadOutlined
} from '@ant-design/icons'
import { analyticsService } from '../services/api/analytics'
import { contactsApi } from '../services/api/contacts'
import { broadcastApi } from '../services/api/broadcast'
import { automationApi } from '../services/api/automation'
import { transactionalNotificationsApi } from '../services/api/transactional_notifications'
import { listMessages } from '../services/api/messages_history'
import type { UserPermissions } from '../services/api/types'
import dayjs from 'dayjs'

interface Props {
  id: string
  path: string
  permissions: UserPermissions | null
  onMenu: () => void
  onFull: () => void
}
type Row = { key: string; name: string; detail: string; meta?: string }
type Page = { rows: Row[]; next?: string; summary?: boolean }

export function PhoneWorkspace({
  id,
  path,
  permissions,
  onMenu,
  onFull
}: Props) {
  const { t } = useLingui()
  const base = '/console/workspace/' + id
  const section = path.slice(base.length).split('/')[1] || 'analytics'
  const titles: Record<string, string> = {
    analytics: t`Dashboard`,
    broadcasts: t`Broadcasts`,
    contacts: t`Contacts`,
    logs: t`Logs`,
    automations: t`Automations`,
    'transactional-notifications': t`Transactional`,
    'web-analytics': t`Web Analytics`
  }
  const resources: Record<string, keyof UserPermissions> = {
    analytics: 'message_history',
    broadcasts: 'broadcasts',
    contacts: 'contacts',
    logs: 'message_history',
    automations: 'automations',
    'transactional-notifications': 'transactional',
    'web-analytics': 'web_analytics'
  }
  const allowed = (key: string) => !!permissions?.[resources[key]]?.read
  const [search, setSearch] = useState('')
  const [history, setHistory] = useState<string[]>([''])
  const cursor = history[history.length - 1]
  const limit = 25
  const params = { workspace_id: id, limit, offset: Number(cursor) || 0 }
  const next = (count: number) =>
    params.offset + limit < count ? String(params.offset + limit) : undefined
  const date = (str: string) =>
    str ? new Date(str).toLocaleString() : undefined
  const query = useQuery<Page>({
    queryKey: [
      'phone',
      id,
      section,
      cursor,
      search,
      document.documentElement.lang
    ],
    enabled: allowed(section),
    retry: false,
    queryFn: async () => {
      switch (section) {
        case 'contacts': {
          const result = await contactsApi.list({
            workspace_id: id,
            limit,
            cursor,
            email: search || undefined
          })
          return {
            next: result.next_cursor,
            rows: result.contacts.map((c) => ({
              key: c.email,
              name: c.email,
              detail:
                c.full_name ||
                [c.first_name, c.last_name].filter(Boolean).join(' '),
              meta: c.country
            }))
          }
        }
        case 'logs': {
          const result = await listMessages(id, {
            limit,
            cursor,
            contact_email: search || undefined
          })
          return {
            next: result.next_cursor,
            rows: result.messages.map((m) => ({
              key: m.id,
              name: m.contact_email,
              detail: m.failed_at
                ? t`Failed`
                : m.bounced_at
                  ? t`Bounced`
                  : m.clicked_at
                    ? t`Clicked`
                    : m.opened_at
                      ? t`Opened`
                      : m.delivered_at
                        ? t`Delivered`
                        : t`Sent`,
              meta: date(m.sent_at)
            }))
          }
        }
        case 'broadcasts': {
          const result = await broadcastApi.list(params)
          return {
            next: next(result.total_count),
            rows: result.broadcasts.map((b) => ({
              key: b.id,
              name: b.name,
              detail: b.status.replace(/_/g, ' '),
              meta: date(b.created_at)
            }))
          }
        }
        case 'automations': {
          const result = await automationApi.list(params)
          return {
            next: next(result.total),
            rows: result.automations.map((a) => ({
              key: a.id,
              name: a.name,
              detail: a.status,
              meta: date(a.updated_at)
            }))
          }
        }
        case 'transactional-notifications': {
          const result = await transactionalNotificationsApi.list({
            ...params,
            search
          })
          return {
            next: next(result.total),
            rows: result.notifications.map((n) => ({
              key: n.id,
              name: n.name,
              detail: n.description,
              meta: date(n.updated_at)
            }))
          }
        }
        default: {
          const web = section === 'web-analytics'
          const metrics: Record<string, string> = web
            ? {
                sessions: t`Sessions`,
                automated_sessions: t`Automated traffic`
              }
            : {
                count_sent: t`Sent`,
                count_delivered: t`Delivered`,
                count_opened: t`Opens`,
                count_clicked: t`Clicks`,
                count_bounced: t`Bounced`,
                count_unsubscribed: t`Unsubscribed`
              }
          const result = await analyticsService.query(
            {
              schema: web ? 'web_sessions' : 'message_history',
              dimensions: [],
              measures: Object.keys(metrics),
              timezone: Intl.DateTimeFormat().resolvedOptions().timeZone,
              timeDimensions: [
                {
                  dimension: 'created_at',
                  granularity: 'day',
                  dateRange: [
                    dayjs().subtract(6, 'day').format('YYYY-MM-DD'),
                    dayjs().format('YYYY-MM-DD')
                  ]
                }
              ]
            },
            id
          )
          return {
            summary: true,
            rows: Object.entries(metrics).map(([key, name]) => ({
              key,
              name,
              detail: result.data
                .reduce((sum, row) => sum + Number(row[key] ?? 0), 0)
                .toLocaleString()
            }))
          }
        }
      }
    }
  })
  const nav = [
    ['analytics', AppstoreOutlined],
    ['broadcasts', SendOutlined],
    ['contacts', ContactsOutlined],
    ['logs', MailOutlined]
  ] as const
  const navClass =
    'flex flex-1 min-w-0 flex-col items-center justify-center gap-1 py-3 text-[11px]'
  return (
    <>
      {!permissions ? (
        <Spin />
      ) : !allowed(section) ? (
        <Empty description={t`Open the full console to view this page.`}>
          <Button onClick={onFull}>{t`Open full console`}</Button>
        </Empty>
      ) : (
        <>
          <div className="flex items-center justify-between mb-5">
            <div>
              <h1 style={{fontSize:24,lineHeight:1.3,margin:"0 0 4px"}}>{titles[section]}</h1>
              <span className="text-xs text-gray-500">
                {t`Read only`}
                {query.data?.summary && ' · ' + t`Last 7 days`}
              </span>
            </div>
            <Button
              aria-label={t`Refresh`}
              shape="circle"
              size="large"
              icon={<ReloadOutlined />}
              loading={query.isFetching}
              onClick={() => query.refetch()}
            />
          </div>
          {['contacts', 'logs', 'transactional-notifications'].includes(
            section
          ) && (
            <Input.Search
              allowClear
              className="mb-4"
              size="large"
              placeholder={
                section === 'transactional-notifications' ? t`Search` : t`Email`
              }
              onSearch={(value) => {
                setHistory([''])
                setSearch(value.trim())
              }}
            />
          )}
          {query.isLoading ? (
            <Spin />
          ) : query.isError ? (
            <Button onClick={() => query.refetch()}>{t`Refresh`}</Button>
          ) : !query.data?.rows.length ? (
            <Empty description={t`No data available`} />
          ) : (
            <div
              className={
                query.data.summary
                  ? 'grid grid-cols-2 gap-3'
                  : 'bg-white rounded-xl divide-y divide-gray-100'
              }
            >
              {query.data.rows.map((row) => (
                <div
                  key={row.key}
                  className="bg-white rounded-xl p-4 break-words"
                >
                  <div
                    className={
                      query.data.summary ? 'text-gray-500' : 'font-medium'
                    }
                  >
                    {row.name}
                  </div>
                  <div
                    className={
                      query.data.summary
                        ? 'text-2xl font-semibold tabular-nums'
                        : 'capitalize text-gray-600'
                    }
                  >
                    {row.detail}
                  </div>
                  {row.meta && (
                    <div className="mt-1 text-xs text-gray-500">{row.meta}</div>
                  )}
                </div>
              ))}
            </div>
          )}
          <div className="flex justify-between py-4">
            {history.length > 1 && (
              <Button
                onClick={() => setHistory(history.slice(0, -1))}
              >{t`Previous`}</Button>
            )}
            {query.data?.next && (
              <Button
                className="ml-auto"
                onClick={() => setHistory([...history, query.data!.next!])}
              >{t`Next`}</Button>
            )}
          </div>
        </>
      )}
      <nav
        className="fixed bottom-0 inset-x-0 bg-white border-t border-gray-200 flex z-10 shadow-sm"
        style={{ paddingBottom: 'env(safe-area-inset-bottom)' }}
      >
        {nav
          .filter(([key]) => allowed(key))
          .map(([key, Icon]) => (
            <a
              key={key}
              href={base + (key === 'analytics' ? '' : '/' + key)}
              aria-current={section === key ? 'page' : undefined}
              className={
                navClass +
                (section === key
                  ? ' !text-violet-700 font-medium'
                  : ' !text-gray-600')
              }
            >
              <Icon className="text-xl" />
              <span className="max-w-full truncate">{titles[key]}</span>
            </a>
          ))}
        <button
          aria-label={t`More options`}
          onClick={onMenu}
          className={navClass}
        >
          <MenuOutlined className="text-xl" />
          <span className="max-w-full truncate">{t`Menu`}</span>
        </button>
      </nav>
    </>
  )
}
