import type { TreeNode, DimensionFilter } from '../../services/api/segment'
import './Audience.css'
const words = (s?: string) => s?.replace(/_/g, ' ')
const sign: Record<string, string> = {
  gte: '≥',
  lte: '≤',
  gt: '>',
  lt: '<',
  equals: '=',
  eq: '=',
  not_equals: '≠',
  at_least: '≥',
  at_most: '≤',
  exactly: '=',
}
function filters(items?: DimensionFilter[]) {
  return items
    ?.map((item) =>
      [
        [item.field_name, ...(item.json_path ?? [])].join('.'),
        sign[item.operator] ?? words(item.operator),
        item.string_values?.join(', ') ?? item.number_values?.join(', '),
      ].join(' '),
    )
    .join(' ∧ ')
}
export function describeAudience(tree?: TreeNode): string {
  if (!tree) return ''
  if (tree.branch) {
    const items = tree.branch.leaves.map(describeAudience).filter(Boolean)
    return items.length === 1
      ? items[0]
      : '(' + items.join(tree.branch.operator === 'or' ? ' ∨ ' : ' ∧ ') + ')'
  }
  const leaf = tree.leaf
  if (!leaf) return ''
  const goal = leaf.custom_events_goal
  const activity = leaf.contact_timeline
  const list = leaf.contact_list
  const period = goal ?? activity
  const parts = goal
    ? [
        goal.negate ? '¬' : undefined,
        goal.event_name,
        goal.goal_type,
        goal.goal_name,
        goal.aggregate_operator,
        sign[goal.operator] ?? goal.operator,
        goal.value,
        goal.value_2,
      ]
    : activity
      ? [
          activity.kind,
          activity.template_id,
          activity.broadcast_id,
          activity.link_url,
          sign[activity.count_operator],
          activity.count_value,
        ]
      : list
        ? [words(list.operator), list.list_id, list.status]
        : leaf.retention
          ? [words(leaf.retention.operator), leaf.retention.days]
          : []
  return [
    ...parts,
    words(period?.timeframe_operator),
    period?.timeframe_values?.join(' – '),
    filters(period?.filters ?? leaf.contact?.filters),
  ]
    .filter((x) => x != null && x !== '')
    .join(' ')
}
