import React from 'react'
import { Handle, Position, type NodeProps } from '@xyflow/react'
import { Zap } from 'lucide-react'
import { useLingui } from '@lingui/react/macro'
import { BaseNode } from './BaseNode'
import { nodeTypeColors, getNodeDescription } from './constants'
import { useAutomation } from '../context'
import type { AutomationFlowNode } from '../utils/flowConverter'
import type { TimelineTriggerConfig } from '../../../services/api/automation'

type TriggerNodeProps = NodeProps<AutomationFlowNode>

// The trigger's config bag is only partially filled until the trigger is configured, so read it as
// a Partial of the API's trigger config rather than assuming event_kind/frequency are present.
type TriggerConfig = Partial<TimelineTriggerConfig>

export const TriggerNode: React.FC<TriggerNodeProps> = ({ data, selected }) => {
  const { t } = useLingui()
  const { lists, segments } = useAutomation()
  const config = data.config as TriggerConfig
  const hasEventKind = !!config.event_kind
  const frequency = config.frequency === 'every_time' ? t`Every time` : t`Once`

  // Format event kind for display (e.g., "list.subscribed" -> "List Subscribed")
  const formatEventKind = (eventKind: string): string => {
    if (eventKind === 'custom_event') return t`Custom Event`
    const labels: Record<string,string> = {
      'contact.created': t`Created`,
      'contact.updated': t`Updated`,
      'contact.deleted': t`Deleted`,
      'list.subscribed': t`Subscribed`,
      'list.unsubscribed': t`Unsubscribed`,
      'list.confirmed': t`Confirmed`,
      'list.resubscribed': t`Resubscribed`,
      'list.bounced': t`Bounced`,
      'list.complained': t`Complained`,
      'list.pending': t`Pending`,
      'list.removed': t`Removed`,
      'segment.joined': t`Joined`,
      'segment.left': t`Left`,
      'email.opened': t`Opened`,
      'email.clicked': t`Clicked`,
      'email.link_clicked': t`Clicked a link`,
      'email.bounced': t`Bounced`,
      'email.complained': t`Complained`,
      'email.unsubscribed': t`Unsubscribed`,
    }
    const group: Record<string,string> = { contact: t`Contact`, email: t`Email`, list: t`List`, segment: t`Segment` }
    return labels[eventKind] ? [group[eventKind.split('.')[0]], labels[eventKind]].join(' · ') : eventKind
  }

  // Look up list/segment names
  const listName = config.list_id ? lists.find(l => l.id === config.list_id)?.name : undefined
  const segmentName = config.segment_id ? segments.find(s => s.id === config.segment_id)?.name : undefined

  // Build detail string (for list/segment names shown on separate line)
  const getDetailString = () => {
    if (config.event_kind?.startsWith('list.') && listName) {
      return listName
    }
    if (config.event_kind?.startsWith('segment.') && segmentName) {
      return segmentName
    }
    return null
  }

  const detail = getDetailString()

  // Build event display string
  const getEventDisplay = () => {
    if (config.event_kind === 'custom_event' && config.custom_event_name) {
      return t`Custom Event: ${config.custom_event_name}`
    }
    return formatEventKind(config.event_kind!)
  }

  return (
    <>
      <BaseNode
        type="trigger"
        label={t`Trigger`}
        description={getNodeDescription(data.config)}
        icon={<Zap size={16} color={selected ? undefined : nodeTypeColors.trigger} />}
        selected={selected}
      >
        {hasEventKind ? (
          <div>
            <div>{getEventDisplay()}</div>
            {detail && <div className="text-gray-500">{detail}</div>}
            <div className="text-gray-400">{frequency}</div>
          </div>
        ) : (
          <div className="text-orange-500">{t`Configure`}</div>
        )}
      </BaseNode>
      <Handle
        type="source"
        position={Position.Bottom}
        style={{ background: '#3b82f6', width: 10, height: 10 }}
      />
    </>
  )
}
