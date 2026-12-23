import { useEffect, useState } from 'react'
import { useLingui } from '@lingui/react/macro'
import { Button, Flex, Input, Modal, Select, Typography } from 'antd'
import { DeleteOutlined, FilterOutlined } from '@ant-design/icons'
import type { DisplayCondition, EmailBlock } from '../types'

type Props = {
  block: EmailBlock
  onChange: (id: string, block: EmailBlock) => void
  compile?: (tree: EmailBlock, data?: Record<string, unknown>) => Promise<{ html: string }>
  data?: Record<string, unknown>
}
const supported = new Set(
  'section wrapper text image button spacer divider social social-element table navbar navbar-link hero raw accordion accordion-element carousel carousel-image liquid'
    .split(' ')
    .map((s) => 'mj-' + s),
)
const empty = () => ({ variable: '', operator: 'is_present' })
function probe(condition: DisplayCondition): EmailBlock {
  return {
    id: 'root',
    type: 'mjml',
    children: [
      {
        id: 'body',
        type: 'mj-body',
        children: [
          {
            id: 'section',
            type: 'mj-section',
            children: [
              {
                id: 'column',
                type: 'mj-column',
                children: [
                  {
                    id: 'rule',
                    type: 'mj-text',
                    content: 'NF_RULE_MATCH',
                    display_condition: condition,
                  },
                  { id: 'base', type: 'mj-text', content: 'NF_RULE_CHECK' },
                ],
              },
            ],
          },
        ],
      },
    ],
  } as EmailBlock
}

export function Visibility({ block, onChange, compile, data }: Props) {
  const { t } = useLingui()
  const [draft, setDraft] = useState<DisplayCondition>()
  const [result, setResult] = useState<'visible' | 'hidden' | 'error'>()
  const valid = draft?.rules.every(
    (r) =>
      r.variable.length <= 200 &&
      /^[a-zA-Z_][\w-]*(?:\.[a-zA-Z_][\w-]*|\[\d+\])*$/.test(r.variable) &&
      (r.operator.startsWith('is_') ||
        (r.value?.trim() &&
          (!['gt', 'gte', 'lt', 'lte'].includes(r.operator) || Number.isFinite(Number(r.value))))),
  )
  useEffect(() => {
    setResult(undefined)
    if (!draft || !valid || !compile) return
    let active = true
    const timer = setTimeout(async () => {
      try {
        const { html } = await compile(probe(draft), data)
        if (active)
          setResult(
            !html.includes('NF_RULE_CHECK')
              ? 'error'
              : html.includes('NF_RULE_MATCH')
                ? 'visible'
                : 'hidden',
          )
      } catch {
        if (active) setResult('error')
      }
    }, 350)
    return () => {
      active = false
      clearTimeout(timer)
    }
  }, [draft, valid, compile, data])
  if (!supported.has(block.type)) return null
  const operators = {
    is_present: t`Is present`,
    is_absent: t`Is absent`,
    is_true: t`Is true`,
    is_blank: t`Is blank`,
    eq: '=',
    neq: '≠',
    contains: t`Contains`,
    not_contains: t`Does not contain`,
    gt: '>',
    gte: '≥',
    lt: '<',
    lte: '≤',
  }
  function save(display_condition?: DisplayCondition) {
    onChange(block.id, { ...block, display_condition })
    setDraft(undefined)
  }
  return (
    <div className="pt-4 px-5">
      <Button
        block
        icon={<FilterOutlined />}
        type={block.display_condition ? 'primary' : 'default'}
        onClick={() => setDraft(block.display_condition ?? { match: 'all', rules: [empty()] })}
      >{t`Display condition`}</Button>
      {draft && (
        <Modal
          open
          width={640}
          title={t`Display condition`}
          onCancel={() => setDraft(undefined)}
          onOk={() => save(draft)}
          okButtonProps={{ disabled: !valid || result === 'error' || (!!compile && !result) }}
          okText={t`Apply`}
        >
          <Flex vertical gap={12}>
            <Select
              value={draft.match}
              options={[
                { value: 'all', label: t`Match all rules` },
                { value: 'any', label: t`Match any rule` },
              ]}
              onChange={(match) => setDraft({ ...draft, match })}
            />
            {draft.rules.map((r, i) => {
              function patch(change: Partial<typeof r>) {
                if (draft)
                  setDraft({
                    ...draft,
                    rules: draft.rules.map((old, j) => (j === i ? { ...old, ...change } : old)),
                  })
              }
              return (
                <Flex key={i} wrap="wrap" gap={6}>
                  <Input
                    style={{ flex: '2 1 165px' }}
                    aria-label={t`Variable`}
                    placeholder="order.total"
                    maxLength={200}
                    value={r.variable}
                    onChange={(e) => patch({ variable: e.target.value })}
                  />
                  <Select
                    style={{ flex: '1 1 142px' }}
                    aria-label={t`Operator`}
                    value={r.operator}
                    options={Object.entries(operators).map(([value, label]) => ({ value, label }))}
                    onChange={(operator) =>
                      patch({ operator, value: operator.startsWith('is_') ? undefined : r.value })
                    }
                  />
                  {!r.operator.startsWith('is_') && (
                    <Input
                      aria-label={t`Value`}
                      maxLength={200}
                      style={{ flex: '1 1 110px' }}
                      value={r.value}
                      onChange={(e) => patch({ value: e.target.value })}
                    />
                  )}
                  <Button
                    aria-label={t`Delete`}
                    disabled={draft.rules.length === 1}
                    icon={<DeleteOutlined />}
                    onClick={() =>
                      setDraft({ ...draft, rules: draft.rules.filter((_, j) => i !== j) })
                    }
                  />
                </Flex>
              )
            })}
            <Flex justify="space-between" wrap="wrap">
              <Button
                disabled={draft.rules.length >= 20}
                onClick={() => setDraft({ ...draft, rules: [...draft.rules, empty()] })}
              >{t`Add rule`}</Button>
              {block.display_condition && (
                <Button danger type="text" onClick={() => save()}>{t`Remove condition`}</Button>
              )}
            </Flex>
            <Typography.Text
              role="status"
              type={result === 'error' ? 'danger' : result === 'visible' ? 'success' : 'secondary'}
            >
              {!valid
                ? t`Check the variable and value`
                : result === 'visible'
                  ? t`Visible with test data`
                  : result === 'hidden'
                    ? t`Hidden with test data`
                    : result === 'error'
                      ? t`Preview failed`
                      : t`Loading...`}
            </Typography.Text>
          </Flex>
        </Modal>
      )}
    </div>
  )
}
