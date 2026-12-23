import { useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import {
  Alert,
  App,
  Button,
  Card,
  Collapse,
  InputNumber,
  Modal,
  Select,
  Space,
  Spin,
  Typography,
} from 'antd'
import { useLingui } from '@lingui/react/macro'
import { api, downloadCSV } from '../../services/api/client'
import { listsApi } from '../../services/api/list'
import { listSegments } from '../../services/api/segment'

type Days = Record<string, number>
type Policy = {
  categories: Days
  exempt_list_ids?: string[]
  exempt_segment_ids?: string[]
  engagement_event_names?: string[]
}
type Pending = { policy: Policy; effective_at: string }
type Counts = Record<string, { affected: number }>
type View = {
  categories: {
    category: string
    min_days: number
    suggested_days: number
    default_days: number
  }[]
  policy?: Policy
  stored?: Policy & { pending?: Pending }
  defaults: Days
  pending?: Pending
  pending_days?: Days
  pending_at?: string
  event_names?: string[]
  runs?: { id: string; started_at: string; results: Counts }[]
}
type Preview = { categories: Counts; pending: boolean }

export function RetentionDefaults() {
  const { t } = useLingui()
  return (
    <Collapse
      style={{ marginBlock: '16px' }}
      items={[
        {
          key: 'retention',
          label: t`Data retention`,
          children: <RetentionSettings />,
        },
      ]}
    />
  )
}
export function RetentionSettings({ workspaceId: id }: { workspaceId?: string }) {
  const { t } = useLingui()
  const { message } = App.useApp()
  const [draft, setDraft] = useState<Policy>()
  const [review, setReview] = useState<Preview>()
  const [busy, setBusy] = useState(false)
  const workspace_id = id ?? ''
  const root = !id
  const base = '/api/dataRetention.'
  const {
    data: v,
    isLoading,
    refetch,
  } = useQuery({
    queryKey: ['retention', id],
    queryFn: () =>
      api.get<View>(
        base + (root ? 'getDefaults' : 'get?workspace_id=' + encodeURIComponent(workspace_id)),
      ),
    refetchOnWindowFocus: false,
  })
  const lists = useQuery({
    queryKey: ['retentionLists', id],
    queryFn: () => listsApi.list({ workspace_id }),
    enabled: !root,
  })
  const segments = useQuery({
    queryKey: ['retentionSegments', id],
    queryFn: () => listSegments({ workspace_id }),
    enabled: !root,
  })
  if (isLoading) return <Spin />
  if (!v?.categories) return <Alert type="error" message={t`Unable to load retention settings.`} />
  const saved = v.policy ?? v.stored ?? { categories: {} }
  const policy = draft ?? saved
  const pending = v.pending ?? v.stored?.pending
  const date = pending?.effective_at ?? v.pending_at
  const labels: Record<string, string> = {
    inactive_contacts: t`Inactive contacts`,
    message_history: t`Message history`,
    contact_timeline: t`Contact timeline`,
    custom_events: t`Custom events`,
    automation_history: t`Automation history`,
    web_analytics: t`Web analytics`,
    inbound_webhook_events: t`Provider events`,
    webhook_deliveries: t`Webhook deliveries`,
    failed_emails: t`Failed emails`,
  }
  const format = (days: number) => (days ? t`${days} days` : t`Keep forever`)
  const rows = (r: Counts) =>
    Object.entries(r).map(([k, c]) => (
      <div key={k} style={{ display: 'flex', justifyContent: 'space-between', gap: 12 }}>
        <span>{labels[k] ?? k}</span>
        <strong>{c.affected.toLocaleString(document.documentElement.lang || undefined)}</strong>
      </div>
    ))
  async function action(kind: 'preview' | 'save' | 'cancel' | 'export') {
    setBusy(true)
    try {
      if (kind === 'preview') {
        setReview(
          root
            ? {
                categories: {},
                pending: v!.categories.some((s) => {
                  const d = policy.categories[s.category] ?? s.default_days
                  const old = v!.defaults[s.category]
                  return d > 0 && (!old || d < old)
                }),
              }
            : await api.post<Preview>(base + 'preview', {
                workspace_id,
                policy,
              }),
        )
        return
      }
      if (kind === 'export') {
        const file = await downloadCSV(base + 'exportRuns', { workspace_id })
        const a = document.createElement('a')
        a.href = URL.createObjectURL(file)
        a.download = 'retention.csv'
        a.click()
        setTimeout(() => URL.revokeObjectURL(a.href), 1000)
        return
      }
      if (root)
        await api.post(base + 'setDefaults', {
          categories: (kind === 'cancel' ? saved : policy).categories,
        })
      else if (kind === 'cancel') await api.post(base + 'cancelPending', { workspace_id })
      else await api.post(base + 'set', { workspace_id, policy })
      setDraft(undefined)
      setReview(undefined)
      await refetch()
      message.success(t`Settings saved`)
    } catch (e) {
      message.error(e instanceof Error ? e.message : t`Could not update retention settings.`)
    } finally {
      setBusy(false)
    }
  }
  const invalid = v.categories.some((s) => {
    const n = policy.categories[s.category]
    return n !== undefined && n !== 0 && (!Number.isInteger(n) || n < s.min_days || n > 3650)
  })
  const exceptions = [
    ['exempt_list_ids', t`Protect members of these lists`, lists.data?.lists],
    ['exempt_segment_ids', t`Protect members of these segments`, segments.data?.segments],
    [
      'engagement_event_names',
      t`Count these events as activity`,
      v.event_names?.map((name) => ({ id: name, name })),
    ],
  ] as const
  return (
    <Card title={root ? t`Workspace defaults` : t`Data retention`}>
      <Typography.Paragraph>{t`Shorter periods can permanently delete data. Owners receive an email seven days before these changes take effect.`}</Typography.Paragraph>
      {date && (
        <Alert
          showIcon
          type="warning"
          message={t`Scheduled for ${new Date(date).toLocaleString(document.documentElement.lang || undefined)}`}
          description={
            <>
              {Object.entries(v.pending_days ?? pending?.policy.categories ?? {}).map(([k, n]) => (
                <div key={k}>
                  {labels[k]} · {format(n)}
                </div>
              ))}
              {pending && (
                <Button
                  onClick={() => action('cancel')}
                  loading={busy}
                >{t`Cancel pending change`}</Button>
              )}
            </>
          }
        />
      )}
      {v.categories.map(
        ({ category: k, min_days: min, suggested_days: initial, default_days: fallback }) => {
          const d = policy.categories[k]
          const update = (n?: number) => {
            const categories = { ...policy.categories }
            if (n === undefined) delete categories[k]
            else categories[k] = n
            setDraft({ ...policy, categories })
          }
          return (
            <div
              key={k}
              style={{
                display: 'flex',
                gap: 8,
                flexWrap: 'wrap',
                alignItems: 'center',
                paddingBlock: 14,
                borderBottom: '1px solid rgba(128,128,128,.18)',
              }}
            >
              <span style={{ flex: '1 1 165px' }}>{labels[k]}</span>
              <Select
                aria-label={labels[k]}
                style={{ width: 190, maxWidth: '100%' }}
                value={d === undefined ? 'default' : d === 0 ? 'off' : 'days'}
                onChange={(choice) =>
                  update(choice === 'default' ? undefined : choice === 'off' ? 0 : initial)
                }
                options={[
                  {
                    value: 'default',
                    label: t`Default` + ' · ' + format(root ? fallback : v.defaults[k]),
                  },
                  { value: 'off', label: t`Keep forever` },
                  { value: 'days', label: t`Limit in days` },
                ]}
              />
              {d !== undefined && d !== 0 && (
                <InputNumber
                  aria-label={labels[k] + ' ' + t`Days`}
                  value={d}
                  precision={0}
                  min={min}
                  max={3650}
                  onChange={(n) => update(n ?? initial)}
                />
              )}
            </div>
          )
        },
      )}
      {!root &&
        (policy.categories.inactive_contacts ?? v.defaults.inactive_contacts) > 0 &&
        exceptions.map(([key, title, values]) => (
          <div key={key} style={{ marginTop: 16 }}>
            <label>{title}</label>
            <Select
              style={{ width: '100%' }}
              aria-label={title}
              mode="multiple"
              options={values?.map((v) => ({ label: v.name, value: v.id }))}
              value={policy[key] ?? []}
              onChange={(items) => setDraft({ ...policy, [key]: items })}
            />
          </div>
        ))}
      <Space wrap style={{ marginTop: 20 }}>
        <Button
          type="primary"
          disabled={invalid}
          loading={busy}
          onClick={() => action('preview')}
        >{t`Review retention`}</Button>
        {draft && <Button onClick={() => setDraft(undefined)}>{t`Discard changes`}</Button>}
      </Space>
      {!!v.runs?.length && (
        <>
          <Typography.Title level={5}>{t`Recent runs`}</Typography.Title>
          <Collapse
            items={v.runs.map((r) => ({
              key: r.id,
              label: new Date(r.started_at).toLocaleString(document.documentElement.lang || undefined),
              children: rows(r.results),
            }))}
          />
          <Button type="link" onClick={() => action('export')}>{t`Export CSV`}</Button>
        </>
      )}
      <Modal
        open={!!review}
        title={root ? t`Workspace defaults` : t`Records affected today`}
        okText={t`Save retention policy`}
        okButtonProps={{ disabled: !draft }}
        confirmLoading={busy}
        onOk={() => action('save')}
        onCancel={() => setReview(undefined)}
      >
        {review && rows(review.categories)}
        {review?.pending && (
          <Alert
            type="warning"
            showIcon
            message={t`Deletion starts in seven days at the earliest.`}
          />
        )}
      </Modal>
    </Card>
  )
}
