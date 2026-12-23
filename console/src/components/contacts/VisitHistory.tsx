import { useState } from 'react'
import { useQuery, useInfiniteQuery } from '@tanstack/react-query'
import { useLingui } from '@lingui/react/macro'
import { Alert, Button, Collapse, Empty, Flex, Segmented, Spin, Tag, Typography } from 'antd'
import { api } from '../../services/api/client'
import { localTimestamp } from '../../lib/dayjs'

type Visit = {
  id: string
  session_date: string
  created_at: string
  duration_ms: number
  landing_path: string
  channel: string
  device: string
  country: string
  browser: string
  utm_campaign: string
  pageview_count: number
  goal_count: number
  first_goal_name: string | null
}
type Batch = {
  sessions: Visit[]
  next_cursor?: string
  summary?: {
    sessions: number
    goal_sessions: number
    email_sessions: number
    median_duration_ms: number
    first_session: Visit | null
    goals: { goal_name: string; count: number; value: number }[]
    top_pages: { path: string; views: number }[]
  }
}
type Detail = {
  pages: { entered_at: string; path: string; duration_ms: number; page_number: number }[]
  goals: { goal_at: string; goal_name: string; path: string; goal_value: number }[]
  pages_truncated: boolean
  goals_truncated: boolean
}
function VisitPath({ params, zone }: { params: string; zone?: string }) {
  const { t } = useLingui()
  const query = useQuery({
    queryKey: ['visit-path', params],
    queryFn: () => api.get<Detail>('/api/webAnalytics.contactSessionPages?' + params)
  })
  if (query.isError) return <Alert type="error" title={t`Could not load this visit`} />
  if (!query.data) return <Spin />
  const { pages, goals, pages_truncated, goals_truncated } = query.data
  const events = [
    ...pages.map((p) => ({
      date: p.entered_at,
      path: p.path,
      label: Math.round(p.duration_ms / 1000) + 's',
      goal: false
    })),
    ...goals.map((g) => ({
      date: g.goal_at,
      path: g.path,
      label: g.goal_name + (g.goal_value ? ' · ' + g.goal_value : ''),
      goal: true
    }))
  ].sort((a, b) => Date.parse(a.date) - Date.parse(b.date))
  return (
    <>
      {events.map((event, i) => (
        <div key={i} style={{ paddingBlock: 4 }}>
          <Typography.Text type="secondary">{localTimestamp(event.date, zone)}</Typography.Text>{' '}
          {event.path} <Tag color={event.goal ? 'green' : undefined}>{event.label}</Tag>
        </div>
      ))}
      {(pages_truncated || goals_truncated) && (
        <Typography.Text type="secondary">{t`Showing up to 200 pages and 200 goals.`}</Typography.Text>
      )}
    </>
  )
}
export function VisitHistory({
  workspace,
  email,
  zone
}: {
  workspace: string
  email: string
  zone?: string
}) {
  const { t } = useLingui()
  const [filter, setFilter] = useState('all')
  const base = { workspace_id: workspace, email }
  const query = useInfiniteQuery({
    queryKey: ['visit-history', workspace, email, filter],
    initialPageParam: '',
    queryFn: ({ pageParam }) =>
      api.get<Batch>(
        '/api/webAnalytics.contactVisits?' +
          new URLSearchParams({ ...base, filter, cursor: pageParam })
      ),
    getNextPageParam: (page) => page.next_cursor
  })
  const summary = query.data?.pages[0]?.summary
  const rows = query.data?.pages.flatMap((page) => page.sessions) ?? []
  return (
    <Flex vertical gap={12} style={{ paddingBlock: 12, overflowWrap: 'anywhere' }}>
      {summary && (
        <>
          <Typography.Text strong>
            {t`All visits`} · {summary.sessions}
          </Typography.Text>
          <div>
            {t`With goals`} {summary.goal_sessions} · {t`From email`} {summary.email_sessions} ·{' '}
            {t`Median duration`} {Math.round(summary.median_duration_ms / 1000)}s
          </div>
          {summary.first_session && (
            <div>
              {t`First visit`} · {localTimestamp(summary.first_session.created_at, zone)} ·{' '}
              {summary.first_session.landing_path}
            </div>
          )}
          {summary.top_pages.length > 0 && (
            <div>
              {t`Top pages`} ·{' '}
              {summary.top_pages.map((p) => p.path + ' (' + p.views + ')').join(' · ')}
            </div>
          )}
          {summary.goals.length > 0 && (
            <div>
              {t`Goals`} ·{' '}
              {summary.goals
                .map((g) => g.goal_name + ' × ' + g.count + (g.value ? ' (' + g.value + ')' : ''))
                .join(' · ')}
            </div>
          )}
        </>
      )}
      <Segmented
        block
        value={filter}
        onChange={setFilter}
        options={[
          { value: 'all', label: t`All` },
          { value: 'goal', label: t`With goals` },
          { value: 'email', label: t`Email` }
        ]}
      />
      {query.isError && (
        <Alert
          type="error"
          title={t`Could not load visits`}
          action={<Button onClick={() => query.refetch()}>{t`Retry`}</Button>}
        />
      )}
      {query.isLoading ? (
        <Spin />
      ) : rows.length ? (
        <Collapse
          key={filter}
          items={rows.map((v) => ({
            key: v.session_date + v.id,
            label: (
              <>
                <div>
                  {localTimestamp(v.created_at, zone)} · {v.channel} ·{' '}
                  {Math.round(v.duration_ms / 1000)}s
                </div>
                <Typography.Text type="secondary">
                  {[v.landing_path, v.utm_campaign, v.device, v.browser, v.country]
                    .filter(Boolean)
                    .join(' · ')}
                </Typography.Text>{' '}
                {v.goal_count > 0 && (
                  <Tag color="green">
                    {v.first_goal_name} ({v.goal_count})
                  </Tag>
                )}
              </>
            ),
            children: (
              <VisitPath
                zone={zone}
                params={new URLSearchParams({
                  ...base,
                  session_id: v.id,
                  session_date: v.session_date
                }).toString()}
              />
            )
          }))}
        />
      ) : (
        !query.isError && <Empty description={t`No matching visits`} />
      )}
      {query.hasNextPage && (
        <Button
          loading={query.isFetchingNextPage}
          onClick={() => query.fetchNextPage()}
        >{t`Load more visits`}</Button>
      )}
    </Flex>
  )
}
