import { useLingui } from '@lingui/react/macro'
import { useInfiniteQuery } from '@tanstack/react-query'
import { Button, Empty, Spin } from 'antd'
import { listMessages, type MessageDate } from '../../services/api/messages_history'

type Props = {
  workspaceId: string
  broadcastId: string
  date: MessageDate
  label: string
  onClose: () => void
}

export function RecipientList({ workspaceId, broadcastId, date, label, onClose }: Props) {
  const { t, i18n } = useLingui()
  const query = useInfiniteQuery({
    queryKey: ['broadcast-recipients', workspaceId, broadcastId, date],
    initialPageParam: '',
    queryFn: ({ pageParam }) =>
      listMessages(workspaceId, {
        broadcast_id: broadcastId,
        order_by: date,
        order: 'desc',
        cursor: pageParam,
        limit: 20
      }),
    getNextPageParam: (page) => page.next_cursor || undefined
  })
  const rows = query.data?.pages.flatMap((page) => page.messages ?? []) ?? []
  const format = new Intl.DateTimeFormat(i18n.locale, {
    dateStyle: 'medium',
    timeStyle: 'medium'
  })
  const params = new URLSearchParams({
    broadcast_id: broadcastId,
    ['is_' + date.slice(0, -3)]: 'true'
  })
  return (
    <section aria-label={label} className="mt-4 border-t border-gray-200 pt-4">
      <div className="flex items-center flex-wrap gap-2 mb-2">
        <strong className="mr-auto">
          {t`Messages`} · {label}
        </strong>
        <Button
          type="link"
          size="small"
          href={`/console/workspace/${workspaceId}/logs?${params}`}
        >{t`View Logs`}</Button>
        <Button size="small" onClick={onClose}>{t`Close`}</Button>
      </div>
      {query.isPending ? (
        <Spin />
      ) : (
        !rows.length &&
        !query.isError && (
          <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description={t`No messages found`} />
        )
      )}
      <ul className="list-none p-0 m-0 max-h-96 overflow-auto">
        {rows.map((row) => {
          const stamp = row[date]
          return (
            <li
              key={row.id}
              className="flex flex-wrap gap-x-3 items-center py-2 border-b border-gray-100"
            >
              <span className="mr-auto [overflow-wrap:anywhere]">{row.contact_email}</span>
              {stamp && (
                <time className="text-gray-600 text-xs tabular-nums" dateTime={stamp}>
                  {format.format(new Date(stamp))}
                </time>
              )}
            </li>
          )
        })}
      </ul>
      {query.isError ? (
        <Button onClick={() => query.refetch()}>{t`Refresh`}</Button>
      ) : (
        query.hasNextPage && (
          <Button
            className="mt-2"
            loading={query.isFetchingNextPage}
            onClick={() => query.fetchNextPage()}
          >{t`Load More`}</Button>
        )
      )}
    </section>
  )
}
