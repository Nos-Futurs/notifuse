import { Card, Tooltip, Spin } from 'antd'
import { useQuery } from '@tanstack/react-query'
import { useLingui } from '@lingui/react/macro'
import dayjs from '../../lib/dayjs'
import { analyticsService } from '../../services/api/analytics'
import { broadcastApi } from '../../services/api/broadcast'
import type { Workspace } from '../../services/api/types'

type Props = {
  children?: React.ReactNode
  workspace: Workspace
  zone: string
  range: [string, string]
  canWeb: boolean
  canBroadcast: boolean
  owner: boolean
  provider: boolean
  sender: boolean
}
type Metrics = Record<string, unknown>
const sources = ['broadcast', 'transactional', 'automation', 'other']
const colors = ['#5e54d6', '#168773', '#ce7931', '#8a95ac']
const measures = [
  'count_sent',
  'count_opened',
  'count_clicked',
  'count_delivered',
  'count_tracked_opens',
  'count_tracked_clicks',
]
function rate(row: Metrics | undefined, metric: string, base: string) {
  return row && Number(row[base]) ? Number(row[metric]) / Number(row[base]) : null
}

export function Overview({
  workspace: { id },
  children,
  zone,
  range,
  canWeb,
  canBroadcast,
  owner,
  provider,
  sender,
}: Props) {
  const { t, i18n } = useLingui()
  const start = dayjs.utc(range[0])
  const days = dayjs.utc(range[1]).diff(start, 'day') + 1
  const prior = [
    start.subtract(days, 'day').format('YYYY-MM-DD'),
    start.subtract(1, 'day').format('YYYY-MM-DD'),
  ]
  const settings = '/console/workspace/' + encodeURIComponent(id) + '/settings/integrations'
  const totals = (period: string[]) =>
    analyticsService.query(
      {
        schema: 'message_history',
        dimensions: [],
        timezone: zone,
        measures,
        filters: period.length
          ? [{ member: 'sent_at', operator: 'inDateRange', values: period }]
          : [],
      },
      id,
    )
  const key = ['overview', id, zone, ...range]
  const now = useQuery({ queryKey: [...key, 'now'], queryFn: () => totals(range) })
  const then = useQuery({ queryKey: [...key, 'then'], queryFn: () => totals(prior) })
  const ever = useQuery({
    queryKey: ['has-sent', id],
    enabled: owner && Number(now.data?.data?.[0]?.count_sent) === 0,
    queryFn: () =>
      analyticsService.query(
        { schema: 'message_history', dimensions: [], measures: ['last_sent_at'] },
        id,
      ),
  })
  const visits = useQuery({
    queryKey: [...key, 'visits'],
    enabled: canWeb,
    queryFn: () =>
      analyticsService.query(
        {
          schema: 'web_sessions',
          dimensions: [],
          timezone: zone,
          measures: ['sessions'],
          filters: [
            { member: 'created_at', operator: 'inDateRange', values: range },
            { member: 'traffic_type', operator: 'equals', values: ['human'] },
          ],
        },
        id,
      ),
  })
  const daily = useQuery({
    queryKey: [...key, 'daily'],
    queryFn: () =>
      analyticsService.query(
        {
          schema: 'message_history',
          dimensions: ['origin'],
          timezone: zone,
          measures: ['count_sent'],
          timeDimensions: [{ dimension: 'sent_at', granularity: 'day', dateRange: range }],
          limit: days * 4,
        },
        id,
      ),
  })
  const upcoming = useQuery({
    queryKey: ['upcoming', id],
    enabled: canBroadcast,
    queryFn: () => broadcastApi.list({ workspace_id: id, statuses: ['scheduled'], limit: 100 }),
  })
  const labels = [t`Broadcasts`, t`Transactional`, t`Automations`, t`Other`]
  const rows = Array.from({ length: days }, (_, n) => ({
    date: start.add(n, 'day').format('YYYY-MM-DD'),
    values: [0, 0, 0, 0],
  }))
  const byDay = new Map(rows.map((d) => [d.date, d]))
  for (const row of daily.data?.data ?? []) {
    const item = byDay.get(String(row.sent_at_day).slice(0, 10))
    const index = sources.indexOf(String(row.origin))
    if (item && index >= 0) item.values[index] = Number(row.count_sent)
  }
  const peak = Math.max(1, ...rows.map((row) => row.values.reduce((n, k) => n + k, 0)))
  const first =
    owner &&
    Number(now.data?.data?.[0]?.count_sent) === 0 &&
    !!ever.data?.data?.length &&
    !ever.data.data[0].last_sent_at
  const pct = new Intl.NumberFormat(i18n.locale, { style: 'percent', maximumFractionDigits: 1 })
  const dateOf = (b: { schedule?: { scheduled_date?: string; scheduled_time?: string } }) =>
    [b.schedule?.scheduled_date, b.schedule?.scheduled_time].join(' ')
  const queue = [...(upcoming.data?.broadcasts ?? [])]
    .filter((b) => b.status === 'scheduled')
    .sort((a, b) => dateOf(a).localeCompare(dateOf(b)))
    .slice(0, 5)
  return (
    <section className="mb-6 space-y-4">
      {first && (
        <Card size="small" title={t`Get started`}>
          <ol className="flex flex-wrap gap-5">
            {[
              [provider, t`Connect an email provider`],
              [sender, t`Add a sender`],
              [false, t`Send your first email`],
            ].map(([done, label], i) => (
              <li key={i}>
                <a href={i < 2 ? settings : '/console/workspace/' + id + '/broadcasts'}>
                  {done ? '✓' : i + 1 + '.'} {label}
                </a>
              </li>
            ))}
          </ol>
        </Card>
      )}
      <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-4">
        {canWeb && (
          <Card size="small" title={t`Website visits`}>
            {visits.isLoading ? (
              <Spin />
            ) : visits.isError ? (
              '—'
            ) : first && !Number(visits.data?.data?.[0]?.sessions) ? (
              t`Site visits will appear here.`
            ) : (
              Number(visits.data?.data?.[0]?.sessions ?? 0).toLocaleString(i18n.locale)
            )}
          </Card>
        )}
        {[
          [t`Delivered`, 'count_delivered', 'count_sent'],
          [t`Open Rate`, 'count_opened', 'count_tracked_opens'],
          [t`Click Rate`, 'count_clicked', 'count_tracked_clicks'],
        ].map(([label, field, base]) => {
          const value = rate(now.data?.data?.[0], field, base),
            previous = rate(then.data?.data?.[0], field, base)
          return (
            <Card key={field} size="small" title={label}>
              {first
                ? t`Available after your first send`
                : value === null
                  ? '—'
                  : pct.format(value)}
              {value !== null && previous !== null && (
                <span className="ml-3 text-gray-500">
                  {value === previous ? '=' : value > previous ? '↑' : '↓'} {pct.format(previous)} ·{' '}
                  {t`Previous`}
                </span>
              )}
            </Card>
          )
        })}
      </div>
      <Card size="small" title={t`Sends per day`}>
        {daily.isError ? (
          t`Error loading data`
        ) : first ? (
          t`Available after your first send`
        ) : (
          <>
            <div className="flex gap-px h-32 items-end" aria-hidden>
              {rows.map((d) => (
                <Tooltip
                  key={d.date}
                  title={
                    <div>
                      {d.date}
                      {d.values.map((n, i) => (
                        <div key={i}>
                          {labels[i]} · {n}
                        </div>
                      ))}
                    </div>
                  }
                >
                  <div className="flex flex-col-reverse h-full flex-1">
                    {d.values.map((n, i) => (
                      <span
                        key={i}
                        style={{ height: (100 * n) / peak + '%', background: colors[i] }}
                      />
                    ))}
                  </div>
                </Tooltip>
              ))}
            </div>
            <div className="flex justify-between text-xs text-gray-500 border-t border-gray-200">
              {range.map((d) => (
                <span key={d}>{d}</span>
              ))}
            </div>
            <ul className="flex flex-wrap justify-center gap-3 text-xs">
              {labels.map((l, i) => (
                <li key={l}>
                  <span style={{ color: colors[i] }}>●</span> {l}
                </li>
              ))}
            </ul>
            <table className="sr-only">
              <caption>{t`Sends per day`}</caption>
              <thead>
                <tr>
                  <th>{t`Date`}</th>
                  {labels.map((l) => (
                    <th key={l}>{l}</th>
                  ))}
                </tr>
              </thead>
              <tbody>
                {rows.map((d) => (
                  <tr key={d.date}>
                    <th scope="row">{d.date}</th>
                    {d.values.map((v, i) => (
                      <td key={i}>{v}</td>
                    ))}
                  </tr>
                ))}
              </tbody>
            </table>
          </>
        )}
      </Card>
      {canBroadcast && (
        <Card size="small" title={t`Upcoming broadcasts`}>
          {upcoming.isLoading ? (
            <Spin />
          ) : upcoming.isError ? (
            t`Error loading data`
          ) : queue.length ? (
            queue.map((b) => (
              <div key={b.id} className="flex flex-wrap justify-between">
                <a href={`/console/workspace/${encodeURIComponent(id)}/broadcasts?id=${encodeURIComponent(b.id)}`}>{b.name}</a>
                <time>
                  {dateOf(b)} {b.schedule?.timezone}
                </time>
              </div>
            ))
          ) : (
            t`No scheduled broadcasts`
          )}
        </Card>
      )}
      {!first && !now.isLoading && !ever.isLoading && children}
    </section>
  )
}
