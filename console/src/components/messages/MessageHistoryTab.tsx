import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useLingui } from '@lingui/react/macro'
import { Typography, Space, Button, Select, Input, Popover, Tooltip, Radio } from 'antd'
import { countMessages, listMessages, MessageHistory } from '../../services/api/messages_history'
import { useAuth } from '../../contexts/AuthContext'
import React, { useState, useMemo, useEffect } from 'react'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import {
  faCircleCheck,
  faCircleXmark,
  faEye,
  faHandPointer,
  faPaperPlane,
} from '@fortawesome/free-regular-svg-icons'
import {
  faTriangleExclamation,
  faBan,
  faArrowRightFromBracket,
} from '@fortawesome/free-solid-svg-icons'
import { MessageHistoryTable } from './MessageHistoryTable'
import { broadcastApi } from '../../services/api/broadcast'
import { listsApi } from '../../services/api/list'

const { Title, Text } = Typography

const STORAGE_KEY = 'message_columns_visibility'

const DEFAULT_VISIBLE_COLUMNS = {
  id: true,
  external_id: false,
  contact_email: true,
  template_id: true,
  broadcast_id: true,
  list_id: true,
  events: true,
  error: false,
  created_at: true,
}

// Simple filter field type
interface FilterOption {
  key: string
  label: React.ReactNode
  options?: { value: string; label: string }[]
}

// Filter keys for URL parsing (defined outside component)
const filterKeys = [
  'created_after',
  'created_before',
  'origin',
  'automation_id',
  'transactional_notification_id',
  'is_sent',
  'is_delivered',
  'is_failed',
  'is_opened',
  'is_clicked',
  'is_bounced',
  'is_complained',
  'is_unsubscribed',
  'channel',
  'contact_email',
  'id',
  'external_id',
  'list_id',
  'template_id',
  'broadcast_id',
  'clicked_url',
  'has_error',
]

// Simple filter interface
interface Filter {
  field: string
  value: string
  label: string
}

interface MessageHistoryTabProps {
  workspaceId: string
  canReadTemplates?: boolean
  canReadBroadcasts?: boolean
  canReadLists?: boolean
}

export const MessageHistoryTab: React.FC<MessageHistoryTabProps> = ({
  workspaceId,
  canReadTemplates,
  canReadLists,
  canReadBroadcasts,
}) => {
  const { t } = useLingui()
  const { workspaces } = useAuth()
  const [currentCursor, setCurrentCursor] = useState<string | undefined>(undefined)
  const [allMessages, setAllMessages] = useState<MessageHistory[]>([])
  const [isLoadingMore, setIsLoadingMore] = useState(false)
  const queryClient = useQueryClient()

  // State for filters
  const [activeFilters, setActiveFilters] = useState<Filter[]>(() => {
    const params = new URLSearchParams(window.location.search)
    return filterKeys
      .filter(
        (field) => params.get(field) && (field !== 'clicked_url' || params.get('broadcast_id')),
      )
      .map((field) => ({ field, value: params.get(field)!, label: '' }))
  })
  const [period, choosePeriod] = useState(
    () =>
      new URLSearchParams(window.location.search).get('period') ||
      (activeFilters.length ? 'all' : '24'),
  )
  const [now, setNow] = useState(() => Date.now())
  const [openPopovers, setOpenPopovers] = useState<Record<string, boolean>>({})
  const [tempFilterValues, setTempFilterValues] = useState<Record<string, string>>({})

  // State for column visibility
  const [visibleColumns, setVisibleColumns] =
    useState<Record<string, boolean>>(DEFAULT_VISIBLE_COLUMNS)

  // Define status filter fields (first line)
  const statusFilterOptions: FilterOption[] = useMemo(
    () => [
      {
        key: 'is_sent',
        label: (
          <Tooltip title={t`Sent`}>
            <FontAwesomeIcon className="!mr-1 opacity-70 text-blue-500" icon={faPaperPlane} />{' '}
            {t`Sent`}
          </Tooltip>
        ),
        options: [
          { value: 'true', label: t`Yes` },
          { value: 'false', label: t`No` },
        ],
      },
      {
        key: 'is_delivered',
        label: (
          <Tooltip title={t`Delivered`}>
            <FontAwesomeIcon className="!mr-1 opacity-70 text-green-500" icon={faCircleCheck} />{' '}
            {t`Delivered`}
          </Tooltip>
        ),
        options: [
          { value: 'true', label: t`Yes` },
          { value: 'false', label: t`No` },
        ],
      },
      {
        key: 'is_failed',
        label: (
          <Tooltip title={t`Failed`}>
            <FontAwesomeIcon className="!mr-1 opacity-70 text-red-500" icon={faCircleXmark} />{' '}
            {t`Failed`}
          </Tooltip>
        ),
        options: [
          { value: 'true', label: t`Yes` },
          { value: 'false', label: t`No` },
        ],
      },
      {
        key: 'is_opened',
        label: (
          <Tooltip title={t`Opened`}>
            <FontAwesomeIcon className="!mr-1 opacity-70 text-purple-500" icon={faEye} />{' '}
            {t`Opened`}
          </Tooltip>
        ),
        options: [
          { value: 'true', label: t`Yes` },
          { value: 'false', label: t`No` },
        ],
      },
      {
        key: 'is_clicked',
        label: (
          <Tooltip title={t`Clicked`}>
            <FontAwesomeIcon className="!mr-1 opacity-70 text-blue-500" icon={faHandPointer} />{' '}
            {t`Clicked`}
          </Tooltip>
        ),
        options: [
          { value: 'true', label: t`Yes` },
          { value: 'false', label: t`No` },
        ],
      },
      {
        key: 'is_bounced',
        label: (
          <Tooltip title={t`Bounced`}>
            <FontAwesomeIcon
              className="!mr-1 opacity-70 text-orange-500"
              icon={faTriangleExclamation}
            />{' '}
            {t`Bounced`}
          </Tooltip>
        ),
        options: [
          { value: 'true', label: t`Yes` },
          { value: 'false', label: t`No` },
        ],
      },
      {
        key: 'is_complained',
        label: (
          <Tooltip title={t`Complained`}>
            <FontAwesomeIcon className="!mr-1 opacity-70 text-red-500" icon={faBan} />{' '}
            {t`Complained`}
          </Tooltip>
        ),
        options: [
          { value: 'true', label: t`Yes` },
          { value: 'false', label: t`No` },
        ],
      },
      {
        key: 'is_unsubscribed',
        label: (
          <Tooltip title={t`Unsubscribed`}>
            <FontAwesomeIcon
              className="!mr-1 opacity-70 text-red-500"
              icon={faArrowRightFromBracket}
            />{' '}
            {t`Unsubscribed`}
          </Tooltip>
        ),
        options: [
          { value: 'true', label: t`Yes` },
          { value: 'false', label: t`No` },
        ],
      },
    ],
    [t],
  )

  // Define other filter fields (second line)
  const otherFilterOptions: FilterOption[] = useMemo(
    () => [
      {
        key: 'channel',
        label: t`Channel`,
        options: [
          { value: 'email', label: t`Email` },
          { value: 'sms', label: t`SMS` },
          { value: 'push', label: t`Push` },
        ],
      },
      {
        key: 'origin',
        label: t`Origin`,
        options: [
          { value: 'broadcast', label: t`Broadcast` },
          { value: 'automation', label: t`Automation` },
          { value: 'transactional', label: t`Transactional` },
        ],
      },
      { key: 'automation_id', label: t`Automation ID` },
      { key: 'transactional_notification_id', label: t`Transactional ID` },
      { key: 'contact_email', label: t`Contact Email` },
      { key: 'id', label: t`Message ID` },
      { key: 'external_id', label: t`External ID` },
      { key: 'list_id', label: t`List ID` },
      { key: 'template_id', label: t`Template ID` },
      { key: 'broadcast_id', label: t`Broadcast ID` },
      { key: 'clicked_url', label: t`Link URL` },
      {
        key: 'has_error',
        label: t`Has Error`,
        options: [
          { value: 'true', label: t`With Errors` },
          { value: 'false', label: t`No Errors` },
        ],
      },
    ],
    [t],
  )

  // Combined filter options for lookups
  const filterOptions: FilterOption[] = useMemo(
    () => [...statusFilterOptions, ...otherFilterOptions],
    [statusFilterOptions, otherFilterOptions],
  )

  // Fetch broadcasts for the workspace
  const { data: broadcastsData } = useQuery({
    enabled: !!canReadBroadcasts,
    queryKey: ['broadcasts', workspaceId],
    queryFn: async () => {
      return broadcastApi.list({
        workspace_id: workspaceId,
        limit: 1000,
      })
    },
    staleTime: 5 * 60 * 1000, // 5 minutes
  })

  // Fetch lists for the workspace
  const { data: listsData } = useQuery({
    enabled: !!canReadLists,
    queryKey: ['lists', workspaceId],
    queryFn: async () => {
      return listsApi.list({ workspace_id: workspaceId })
    },
    staleTime: 5 * 60 * 1000, // 5 minutes
  })

  // Create lookup maps
  const broadcastMap = useMemo(() => {
    if (!broadcastsData?.broadcasts) return new Map()
    return new Map(broadcastsData.broadcasts.map((b) => [b.id, b]))
  }, [broadcastsData])

  const listMap = useMemo(() => {
    if (!listsData?.lists) return new Map()
    return new Map(listsData.lists.map((l) => [l.id, l]))
  }, [listsData])

  // Create API filters from active filters
  const apiFilters = useMemo(() => {
    const base: Record<string, string | boolean> = {}
    if (['24', '168', '720'].includes(period))
      base.created_after = new Date(now - Number(period) * 3600000).toISOString()
    return activeFilters.reduce((filters, filter) => {
      const { field, value } = filter

      // Special case for has_error which needs to be converted to boolean
      if (field === 'has_error') {
        filters[field] = value === 'true'
      } else if (field === 'is_sent') {
        filters[field] = value === 'true'
      } else if (field === 'is_delivered') {
        filters[field] = value === 'true'
      } else if (field === 'is_failed') {
        filters[field] = value === 'true'
      } else if (field === 'is_opened') {
        filters[field] = value === 'true'
      } else if (field === 'is_clicked') {
        filters[field] = value === 'true'
      } else if (field === 'is_bounced') {
        filters[field] = value === 'true'
      } else if (field === 'is_complained') {
        filters[field] = value === 'true'
      } else if (field === 'is_unsubscribed') {
        filters[field] = value === 'true'
      } else {
        filters[field] = value
      }

      return filters
    }, base)
  }, [activeFilters, period, now])
  const scope = Object.fromEntries(
    Object.entries(apiFilters).filter(([field]) => !field.startsWith('is_')),
  )
  const counts = useQuery({
    queryKey: ['message-counts', workspaceId, scope],
    queryFn: () => countMessages(workspaceId, scope),
    staleTime: 5000,
    retry: false,
  })
  const statusLabels = {
    total: t`All`,
    delivered: t`Delivered`,
    opened: t`Opened`,
    clicked: t`Clicked`,
    failed: t`Failed`,
    bounced: t`Bounced`,
    complained: t`Complained`,
  }
  const quickStatus = (key: string) =>
    setActiveFilters((old) => [
      ...old.filter((f) => !f.field.startsWith('is_')),
      ...(key === 'total' ? [] : [{ field: 'is_' + key, value: 'true', label: '' }]),
    ])
  const find = (text: string) => {
    const value = text.trim()
    setActiveFilters((old) => [
      ...old.filter((f) => !['id', 'contact_email'].includes(f.field)),
      ...(value ? [{ field: value.includes('@') ? 'contact_email' : 'id', value, label: '' }] : []),
    ])
  }

  // Find the current workspace from the workspaces array
  const currentWorkspace = workspaces.find((workspace) => workspace.id === workspaceId)

  // Load saved column visibility from localStorage on mount
  useEffect(() => {
    const savedState = localStorage.getItem(STORAGE_KEY)
    if (savedState) {
      const parsedState = JSON.parse(savedState)
      // Merge with defaults to ensure all fields exist
      // eslint-disable-next-line react-hooks/set-state-in-effect
      setVisibleColumns({
        ...DEFAULT_VISIBLE_COLUMNS,
        ...parsedState,
      })
    }
  }, [])

  // Handle column visibility change
  const handleColumnVisibilityChange = (key: string, visible: boolean) => {
    setVisibleColumns((prev) => {
      const newState = { ...prev, [key]: visible }
      // Save to localStorage
      localStorage.setItem(STORAGE_KEY, JSON.stringify(newState))
      return newState
    })
  }

  // Update URL when filters change
  React.useEffect(() => {
    const searchParams = new URLSearchParams({ tab: 'messages', period })

    activeFilters.forEach((filter) => {
      searchParams.set(filter.field, filter.value)
    })

    const newUrl =
      window.location.pathname + (searchParams.toString() ? `?${searchParams.toString()}` : '')

    window.history.replaceState(window.history.state, '', newUrl)
  }, [activeFilters, period])

  // Fetch message history
  const {
    data: messagesData,
    isLoading,
    error,
  } = useQuery({
    queryKey: ['messages-history', workspaceId, apiFilters, currentCursor],
    queryFn: async () => {
      return listMessages(workspaceId, {
        ...apiFilters,
        limit: 20,
        cursor: currentCursor,
      })
    },
    staleTime: 5000,
    refetchOnWindowFocus: false,
  })

  // Reset the cursor and accumulated messages when filters change
  React.useEffect(() => {
    setAllMessages([])
    setCurrentCursor(undefined)
    queryClient.resetQueries({ queryKey: ['messages-history', workspaceId] })
  }, [apiFilters, workspaceId, queryClient])

  // Update allMessages when data changes
  React.useEffect(() => {
    // If data is still loading or not available, don't update
    if (isLoading || !messagesData) return

    if (messagesData.messages) {
      if (!currentCursor) {
        // Initial load or filter change - replace all messages
        setAllMessages(messagesData.messages)
      } else if (messagesData.messages.length > 0) {
        // If we have a cursor and new messages, append them
        setAllMessages((prev) => [...prev, ...messagesData.messages])
      }
    }

    // Reset loading more flag
    setIsLoadingMore(false)
  }, [messagesData, currentCursor, isLoading])

  // Load more messages
  const handleLoadMore = () => {
    if (messagesData?.next_cursor) {
      setIsLoadingMore(true)
      setCurrentCursor(messagesData.next_cursor)
    }
  }

  // Handle applying a filter
  const applyFilter = (field: string, value: string) => {
    // Remove any existing filter for this field
    const updatedFilters = activeFilters.filter(
      (f) => f.field !== field && !(field === 'broadcast_id' && f.field === 'clicked_url'),
    )

    // Add the new filter if it has a value
    if (value) {
      const filterOption = filterOptions.find((option) => option.key === field)
      if (filterOption) {
        updatedFilters.push({
          field,
          value,
          label: '',
        })
      }
    }

    setActiveFilters(updatedFilters)
    setOpenPopovers({ ...openPopovers, [field]: false })
  }

  // Handle clearing a filter
  const clearFilter = (field: string) => {
    setActiveFilters(
      activeFilters.filter(
        (f) => f.field !== field && !(field === 'broadcast_id' && f.field === 'clicked_url'),
      ),
    )
    setTempFilterValues({ ...tempFilterValues, [field]: '' })
    setOpenPopovers({ ...openPopovers, [field]: false })
  }

  // Clear all filters
  const clearAllFilters = () => {
    setActiveFilters([])
    setTempFilterValues({})
    // Clear URL params
    window.history.pushState({ path: window.location.pathname }, '', window.location.pathname)
  }

  // Render filter buttons for a specific filter group
  const renderFilterGroup = (options: FilterOption[]) => {
    return options.map((option) => {
      if (option.key === 'clicked_url' && !apiFilters.broadcast_id) return null
      const isActive = activeFilters.some((f) => f.field === option.key)
      const activeFilter = activeFilters.find((f) => f.field === option.key)

      return (
        <Popover
          key={option.key}
          trigger="click"
          placement="bottom"
          open={openPopovers[option.key]}
          onOpenChange={(visible) => {
            // Initialize temp value when opening
            if (visible && activeFilter) {
              setTempFilterValues({
                ...tempFilterValues,
                [option.key]: activeFilter.value,
              })
            }
            setOpenPopovers({ ...openPopovers, [option.key]: visible })
          }}
          content={
            <div style={{ width: 200 }}>
              {option.options ? (
                // Check if this is a boolean field (has only Yes/No options)
                option.options.length === 2 &&
                option.options.every((opt) => opt.value === 'true' || opt.value === 'false') ? (
                  <Radio.Group
                    style={{ width: '100%', marginBottom: 8 }}
                    value={tempFilterValues[option.key] || undefined}
                    onChange={(e) =>
                      setTempFilterValues({
                        ...tempFilterValues,
                        [option.key]: e.target.value,
                      })
                    }
                  >
                    <div className="flex flex-col gap-1">
                      {option.options.map((opt) => (
                        <Radio key={opt.value} value={opt.value}>
                          {opt.label}
                        </Radio>
                      ))}
                    </div>
                  </Radio.Group>
                ) : (
                  <Select
                    style={{ width: '100%', marginBottom: 8 }}
                    placeholder={`Select ${option.label}`}
                    value={tempFilterValues[option.key] || undefined}
                    onChange={(value) =>
                      setTempFilterValues({
                        ...tempFilterValues,
                        [option.key]: value,
                      })
                    }
                    options={option.options}
                    allowClear
                  />
                )
              ) : (
                <Input
                  placeholder={`Enter ${option.label}`}
                  value={tempFilterValues[option.key] || ''}
                  onChange={(e) =>
                    setTempFilterValues({
                      ...tempFilterValues,
                      [option.key]: e.target.value,
                    })
                  }
                  style={{ marginBottom: 8 }}
                />
              )}

              <div className="flex gap-2">
                <Button
                  type="primary"
                  size="small"
                  style={{ flex: 1 }}
                  onClick={() => applyFilter(option.key, tempFilterValues[option.key] || '')}
                >
                  {t`Apply`}
                </Button>

                {isActive && (
                  <Button danger size="small" onClick={() => clearFilter(option.key)}>
                    {t`Clear`}
                  </Button>
                )}
              </div>
            </div>
          }
        >
          <Button type={isActive ? 'primary' : 'default'} size="small">
            {isActive ? (
              <span className="truncate" style={{ maxWidth: 250 }} title={activeFilter!.value}>
                {option.label}: {activeFilter!.value}
              </span>
            ) : (
              option.label
            )}
          </Button>
        </Popover>
      )
    })
  }

  // Render filter buttons
  const renderFilterButtons = () => {
    return (
      <div className="flex flex-col gap-2">
        {/* First line: Status filters */}
        <div className="flex items-center gap-2">
          <span className="text-sm font-medium text-gray-600">{t`Status`}:</span>
          <Space wrap>{renderFilterGroup(statusFilterOptions)}</Space>
        </div>

        {/* Second line: Other filters */}
        <div className="flex items-center gap-2">
          <span className="text-sm font-medium text-gray-600">{t`Filters`}:</span>
          <Space wrap>
            {renderFilterGroup(otherFilterOptions)}
            {activeFilters.length > 0 && (
              <Button size="small" onClick={clearAllFilters}>
                {t`Clear All`}
              </Button>
            )}
          </Space>
        </div>
      </div>
    )
  }

  if (error) {
    return (
      <div>
        <Title level={4}>{t`Error loading data`}</Title>
        <Text type="danger">{(error as Error)?.message}</Text>
      </div>
    )
  }

  if (!currentWorkspace) {
    return <div>{t`Loading...`}</div>
  }

  return (
    <div>
      <Space wrap className="my-3">
        <Input.Search
          allowClear
          aria-label={t`Email or message ID`}
          placeholder={t`Email or message ID`}
          onSearch={find}
          style={{ width: 246, maxWidth: '100%' }}
        />
        <Select
          aria-label={t`Period`}
          value={period}
          onChange={(value) => {
            setNow(Date.now())
            choosePeriod(value)
            setActiveFilters((old) =>
              old.filter((f) => !['created_after', 'created_before'].includes(f.field)),
            )
          }}
          options={[
            { value: '24', label: t`Last 24 hours` },
            { value: '168', label: t`Last 7 days` },
            { value: '720', label: t`Last 30 days` },
            { value: 'all', label: t`All time` },
          ]}
        />
      </Space>
      {counts.data && (
        <div className="flex flex-wrap gap-2 mb-4">
          {(Object.keys(statusLabels) as Array<keyof typeof statusLabels>).map((key) => (
            <Button
              key={key}
              size="small"
              type={
                activeFilters.some((f) => f.field === 'is_' + key && f.value === 'true')
                  ? 'primary'
                  : 'default'
              }
              onClick={() => quickStatus(key)}
            >
              {statusLabels[key]} · {(counts.data?.[key] ?? 0).toLocaleString()}
            </Button>
          ))}
        </div>
      )}
      <details className="mb-4" open={activeFilters.length > 0}>
        <summary className="cursor-pointer">{t`Filters`}</summary>
        <div className="my-3">{renderFilterButtons()}</div>
      </details>

      <MessageHistoryTable
        canReadTemplates={canReadTemplates}
        messages={allMessages}
        loading={isLoading}
        isLoadingMore={isLoadingMore}
        workspace={currentWorkspace}
        nextCursor={messagesData?.next_cursor}
        onLoadMore={handleLoadMore}
        show_email={true}
        onRefresh={() => {
          setNow(Date.now())
          void counts.refetch()
          queryClient.resetQueries({ queryKey: ['messages-history', workspaceId, apiFilters] })
        }}
        bordered={true}
        size="middle"
        broadcastMap={broadcastMap}
        listMap={listMap}
        visibleColumns={visibleColumns}
        onColumnVisibilityChange={handleColumnVisibilityChange}
      />
    </div>
  )
}
