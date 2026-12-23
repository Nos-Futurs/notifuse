import { useNavigate, useSearch } from '@tanstack/react-router'
import dayjs from 'dayjs'
import { DatePicker, Input, Grid } from 'antd'
import { useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import {
  Alert,
  Button,
  InputNumber,
  Modal,
  Select,
  Space,
  Table,
  Tag,
  Typography,
  message,
} from 'antd'
import { useLingui } from '@lingui/react/macro'
import { api, downloadCSV } from '../../services/api/client'

interface Entry {
  id: string
  occurred_at: string
  subject?: string
  actor_name: string
  actor_type: string
  actor_id: string
  action: string
  status_code: number
  request_id: string
}
interface Page {
  logs: Entry[]
  next_cursor: string
  retention_days: number
}

export function AuditTab({ workspaceId, canWrite }: { workspaceId: string; canWrite: boolean }) {
  const { t } = useLingui()
  const describe = (entry: Entry) => {
    const [entity, verb] = entry.action.split('.')
    const words = (s: string) => s.replace(/([a-z])([A-Z])/g, '$1 $2').toLowerCase()
    const resource = words(entity)
    const operation = words(verb || entity) + ' · ' + resource
    if (entry.status_code >= 400) return t`Failed to run ${operation}`
    const member = entry.subject
    if (entry.action === 'workspaces.inviteMember' && member) return t`Invited ${member}`
    if (entry.action === 'blogThemes.create' && member)
      return `${t`Created ${resource}`} · ${member}`
    switch (verb) {
      case 'get':
      case 'list':
      case 'count':
      case 'query':
        return t`Viewed ${resource}`
      case 'create':
        return t`Created ${resource}`
      case 'delete':
        return t`Deleted ${resource}`
      case 'update':
      case 'upsert':
        return t`Updated ${resource}`
      default:
        return t`Ran ${operation}`
    }
  }
  const [pages, setPages] = useState([''])
  const mobile = !Grid.useBreakpoint().md
  const navigate = useNavigate()
  const search = useSearch({ strict: false }) as Record<string, unknown>
  const filters: Record<string, string> = {}
  for (const key of ['action', 'resource', 'actor_id', 'outcome', 'from', 'to']) {
    const v = search[key]
    if (typeof v === 'string' && v && (!['from', 'to'].includes(key) || dayjs(v).isValid()))
      filters[key] = v
  }
  const { action, resource, actor_id, outcome, from, to } = filters
  const change = (patch: Record<string, string | undefined>) => {
    setPages([''])
    void navigate({ to: '.', search: { tab: 'audit', ...filters, ...patch }, replace: true })
  }
  const [editing, setEditing] = useState<number | null>(null)
  const [busy, setBusy] = useState(false)
  const cursor = pages[pages.length - 1]
  const base = new URLSearchParams({ workspace_id: workspaceId })
  const actions = useQuery({
    queryKey: ['audit-actions', workspaceId],
    queryFn: () =>
      api.get<{ actions: { action: string; category: string }[] }>(
        '/api/auditLogs.actions?' + base,
      ),
  })
  const { data, isFetching, error, refetch } = useQuery({
    queryKey: ['audit-log', workspaceId, filters, cursor],
    queryFn: () => {
      const params = new URLSearchParams(base)
      params.set('limit', '25')
      Object.entries(filters).forEach(([key, v]) => params.set(key, v))
      if (cursor) params.set('cursor', cursor)
      return api.get<Page>('/api/auditLogs.list?' + params)
    },
  })
  const exportCSV = async () => {
    setBusy(true)
    try {
      const blob = await downloadCSV('/api/auditLogs.export', {
        workspace_id: workspaceId,
        format: 'csv',
        resource,
        actor_id,
        outcome,
        from,
        to,
        actions: action ? [action] : [],
      })
      const link = document.createElement('a')
      link.href = URL.createObjectURL(blob)
      link.download = 'audit.csv'
      link.click()
      setTimeout(() => URL.revokeObjectURL(link.href), 30000)
    } catch {
      message.error(t`Export failed`)
    } finally {
      setBusy(false)
    }
  }
  const save = async () => {
    setBusy(true)
    try {
      await api.post('/api/workspaces.setAuditLogSettings', {
        workspace_id: workspaceId,
        settings: { retention_days: editing },
      })
      setEditing(null)
      await refetch()
    } catch {
      message.error(t`Could not update retention`)
    } finally {
      setBusy(false)
    }
  }
  return (
    <div className="flex flex-col gap-4 min-w-0">
      <div className="flex flex-wrap gap-3 justify-between">
        <Space wrap>
          <DatePicker.RangePicker
            style={{ maxWidth: '100%' }}
            value={from && to ? [dayjs(from), dayjs(to)] : null}
            onChange={(v) =>
              change({
                from: v?.[0]?.startOf('day').toISOString(),
                to: v?.[1]?.endOf('day').toISOString(),
              })
            }
          />
          <Input.Search
            key={actor_id}
            defaultValue={actor_id}
            allowClear
            placeholder={t`Actor ID`}
            aria-label={t`Actor ID`}
            onSearch={(v) => change({ actor_id: v.trim() || undefined })}
          />
          <Select
            allowClear
            aria-label={t`Resource`}
            placeholder={t`Resource`}
            style={{ width: 175 }}
            value={resource}
            options={Array.from(new Set(actions.data?.actions.map((a) => a.category))).map(
              (value) => ({ value, label: value }),
            )}
            onChange={(v) => change({ resource: v, action: undefined })}
          />
          <Select
            allowClear
            aria-label={t`Status`}
            placeholder={t`Status`}
            style={{ width: 140 }}
            value={outcome}
            options={[
              { value: 'success', label: t`Success` },
              { value: 'failure', label: t`Failed` },
            ]}
            onChange={(v) => change({ outcome: v })}
          />
          <Select
            allowClear
            showSearch
            aria-label={t`Action`}
            placeholder={t`All actions`}
            style={{ width: 260, maxWidth: '100%' }}
            value={action}
            options={actions.data?.actions
              .filter((a) => !resource || a.category === resource)
              .map((a) => ({ value: a.action, label: a.action }))}
            onChange={(v) => change({ action: v })}
          />
        </Space>
        <Space wrap>
          <Button
            onClick={() => {
              setPages([''])
              void refetch()
              void actions.refetch()
            }}
          >{t`Refresh`}</Button>
          {canWrite && (
            <Button
              disabled={!data}
              onClick={() => setEditing(data?.retention_days ?? 0)}
            >{t`Retention`}</Button>
          )}
          <Button type="primary" loading={busy} onClick={exportCSV}>{t`Export CSV`}</Button>
        </Space>
      </div>
      {error && <Alert type="error" title={t`Could not load the audit log`} />}
      <Table<Entry>
        rowKey="id"
        loading={isFetching}
        dataSource={data?.logs ?? []}
        pagination={false}
        scroll={mobile ? undefined : { x: 740 }}
        expandable={{
          expandedRowRender: (e) => (
            <Space orientation="vertical">
              <code>{e.action}</code>
              <Typography.Text copyable={{ text: e.request_id }}>
                {t`Request ID`} · {e.request_id}
              </Typography.Text>
              <Typography.Text copyable={{ text: e.actor_id }}>
                {t`Actor ID`} · {e.actor_id}
              </Typography.Text>
            </Space>
          ),
        }}
        columns={
          mobile
            ? [
                {
                  title: t`Action`,
                  render: (_, e) => (
                    <div style={{ overflowWrap: 'anywhere' }}>
                      <Tag color={e.status_code < 400 ? 'green' : 'red'}>{e.status_code}</Tag>
                      {describe(e)}
                      <div>{e.actor_name || e.actor_id}</div>
                      <Typography.Text type="secondary">
                        {new Date(e.occurred_at).toLocaleString(document.documentElement.lang || undefined)}
                      </Typography.Text>
                    </div>
                  ),
                },
              ]
            : [
                {
                  title: t`Time`,
                  dataIndex: 'occurred_at',
                  render: (v) => new Date(v).toLocaleString(document.documentElement.lang || undefined),
                },
                {
                  title: t`Actor`,
                  render: (_, e) => (
                    <span>
                      {e.actor_name || e.actor_id} {e.actor_type === 'api_key' && <Tag>API</Tag>}
                    </span>
                  ),
                },
                { title: t`Action`, render: (_, entry) => describe(entry) },
                {
                  title: t`Status`,
                  dataIndex: 'status_code',
                  render: (code) => <Tag color={code < 400 ? 'green' : 'red'}>{code}</Tag>,
                },
              ]
        }
      />
      <Space>
        <Button
          disabled={pages.length === 1 || isFetching}
          onClick={() => setPages((p) => p.slice(0, -1))}
        >{t`Previous`}</Button>
        <Button
          disabled={!data?.next_cursor || isFetching}
          onClick={() => data?.next_cursor && setPages((p) => [...p, data.next_cursor])}
        >{t`Next`}</Button>
      </Space>
      <Modal
        open={editing !== null}
        title={t`Retention`}
        onCancel={() => setEditing(null)}
        confirmLoading={busy}
        onOk={save}
        okText={t`Save`}
      >
        <label htmlFor="audit-days">{t`Days to keep entries`}</label>
        <InputNumber
          id="audit-days"
          min={0}
          max={36500}
          precision={0}
          value={editing}
          onChange={(n) => setEditing(n ?? 0)}
          className="mx-3"
        />
        <p className="mt-4">{t`Zero keeps all entries. Older entries are permanently deleted during hourly cleanup.`}</p>
      </Modal>
    </div>
  )
}
