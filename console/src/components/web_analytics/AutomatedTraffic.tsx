import { useState } from 'react'
import { Alert, Segmented, Skeleton } from 'antd'
import { useLingui } from '@lingui/react/macro'
import { useWebAnalytics } from './context'
import { Delta } from './Delta'
import { changePercent, toNumber } from './lib/format'
import { countryName } from './lib/isoCountries'
import { buildWebQuery, useWebQuery } from './lib/query'

interface Props {
  current?: Record<string, unknown>
  previous?: Record<string, unknown>
}

export function AutomatedTraffic({ current, previous }: Props) {
  const { t } = useLingui()
  const context = useWebAnalytics()
  const [dimension, setDimension] = useState('landing_path')
  const count = toNumber(current?.automated_sessions)
  const share = toNumber(current?.automated_share)
  const query = buildWebQuery({
    schema: 'web_sessions',
    range: context.resolved,
    timezone: context.timezone,
    dimensions: [dimension],
    measures: ['sessions'],
    filters: [
      ...context.filters,
      { dimension: 'traffic_type', operator: 'equals', values: ['automated'] }
    ],
    limit: 5
  })
  const breakdown = useWebQuery(context.workspaceId, count ? query : null)
  if (current?.automated_sessions == null) return null
  return (
    <section
      aria-label={t`Automated traffic`}
      className="mb-4 grid min-w-0 gap-4 rounded-md border border-gray-200 p-4 md:grid-cols-[1fr_2fr]"
    >
      <div>
        <h3 className="mb-2 text-sm font-medium">{t`Automated traffic`}</h3>
        <div className="flex items-center gap-2">
          <strong className="text-xl tabular-nums">
            {share.toLocaleString(document.documentElement.lang || undefined, { maximumFractionDigits: 2 })}%
          </strong>
          {previous && (
            <Delta
              invertTrend
              decimals={1}
              change={changePercent(share, toNumber(previous.automated_share))}
            />
          )}
        </div>
        <div className="mt-1 text-sm text-gray-600">
          {t`Sessions`} · {count.toLocaleString(document.documentElement.lang || undefined)} / {toNumber(current.sessions).toLocaleString(document.documentElement.lang || undefined)}
        </div>
      </div>
      {count > 0 && (
        <div className="min-w-0">
          <div className="overflow-x-auto">
            <Segmented
              size="small"
              value={dimension}
              onChange={setDimension}
              options={[
                { label: t`Landing pages`, value: 'landing_path' },
                { label: t`Browsers`, value: 'browser' },
                { label: t`Countries`, value: 'country' }
              ]}
            />
          </div>
          {breakdown.error ? (
            <Alert type="error" title={t`Could not load the dashboard`} />
          ) : breakdown.isLoading || breakdown.isPlaceholderData ? (
            <Skeleton active paragraph={{ rows: 1 }} />
          ) : (
            <ol className="mt-2 mb-0 list-none p-0 text-sm">
              {breakdown.data?.data.map((row) => {
                const name = String(row[dimension] || '—')
                return (
                  <li key={name} className="flex items-baseline justify-between gap-3 py-1">
                    <span className="truncate" title={name}>
                      {dimension === 'country' ? countryName(name) : name}
                    </span>
                    <span className="tabular-nums">{toNumber(row.sessions).toLocaleString(document.documentElement.lang || undefined)}</span>
                  </li>
                )
              })}
            </ol>
          )}
        </div>
      )}
    </section>
  )
}
