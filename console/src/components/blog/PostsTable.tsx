import { useState, useEffect } from 'react'
import { useLingui } from '@lingui/react/macro'
import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query'
import {
  Typography,
  Button,
  Table,
  Space,
  message,
  TableColumnType,
  Card,
  Empty,
  Segmented,
  Input,
  Grid,
  Popconfirm,
  Tooltip,
  Popover,
} from 'antd'
import { useParams, useSearch, useNavigate } from '@tanstack/react-router'
import { blogPostsApi, blogCategoriesApi, BlogPost, BlogPostStatus } from '../../services/api/blog'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faPenToSquare, faTrashCan, faEyeSlash } from '@fortawesome/free-regular-svg-icons'
import { faExternalLinkAlt } from '@fortawesome/free-solid-svg-icons'
import { PlusOutlined } from '@ant-design/icons'
import { useWorkspacePermissions, useAuth } from '../../contexts/AuthContext'
import dayjs from '../../lib/dayjs'
import { PostDrawer } from './PostDrawer'
import { DeletePostModal } from './DeletePostModal'
import { PostStatusTag } from './PostStatusTag'
import { CategoryDrawer } from './CategoryDrawer'
import { DeleteCategoryModal } from './DeleteCategoryModal'
import { MissingMetaTagsWarning } from '../seo/MissingMetaTagsWarning'
import { PublishModal } from './PublishModal'

const { Title, Paragraph } = Typography

interface PostsSearch {
  status?: BlogPostStatus
  category_id?: string
}

export function PostsTable() {
  const { t } = useLingui()
  const { workspaceId } = useParams({ from: '/console/workspace/$workspaceId/blog' })
  const navigate = useNavigate({ from: '/console/workspace/$workspaceId/blog' })
  const search = useSearch({ from: '/console/workspace/$workspaceId/blog' }) as PostsSearch
  const queryClient = useQueryClient()
  const compact = !Grid.useBreakpoint().md
  const { permissions } = useWorkspacePermissions(workspaceId)
  const { workspaces } = useAuth()

  // All hooks must be called before any conditional returns
  const [drawerOpen, setDrawerOpen] = useState(false)
  const [editingPost, setEditingPost] = useState<BlogPost | null>(null)
  const [deleteModalOpen, setDeleteModalOpen] = useState(false)
  const [postToDelete, setPostToDelete] = useState<BlogPost | null>(null)
  const [publishModalOpen, setPublishModalOpen] = useState(false)
  const [postToPublish, setPostToPublish] = useState<BlogPost | null>(null)
  const [categoryDrawerOpen, setCategoryDrawerOpen] = useState(false)
  const [deleteCategoryModalOpen, setDeleteCategoryModalOpen] = useState(false)

  const status = (search.status || 'all') as BlogPostStatus
  const categoryId = search.category_id

  // Fetch categories for filter
  const { data: categoriesData } = useQuery({
    queryKey: ['blog-categories', workspaceId],
    queryFn: () => blogCategoriesApi.list(workspaceId),
  })

  const [page, setPage] = useState(1)
  const [title, setTitle] = useState('')
  const [query, setQuery] = useState('')
  useEffect(() => {
    const timer = setTimeout(() => setQuery(title.trim()), 250)
    return () => clearTimeout(timer)
  }, [title])
  useEffect(() => setPage(1), [workspaceId, status, categoryId, query])
  const pageSize = 50
  // Fetch posts
  const { data, isLoading } = useQuery({
    queryKey: ['blog-posts', workspaceId, status, categoryId, page, query],
    queryFn: () =>
      blogPostsApi.list(workspaceId, {
        status,
        category_id: categoryId,
        limit: pageSize,
        page,
        search: query,
      }),
  })

  const deleteMutation = useMutation({
    mutationFn: (id: string) => blogPostsApi.delete(workspaceId, { id }),
    onSuccess: () => {
      message.success(t`Post deleted successfully`)
      queryClient.invalidateQueries({ queryKey: ['blog-posts', workspaceId] })
      setDeleteModalOpen(false)
      setPostToDelete(null)
    },
    onError: (error: Error) => {
      const errorMsg = error?.message || t`Failed to delete post`
      message.error(errorMsg)
    },
  })

  const unpublishMutation = useMutation({
    mutationFn: (id: string) => blogPostsApi.unpublish(workspaceId, { id }),
    onSuccess: () => {
      message.success(t`Post unpublished successfully`)
      queryClient.invalidateQueries({ queryKey: ['blog-posts', workspaceId] })
    },
    onError: (error: Error) => {
      const errorMsg = error?.message || t`Failed to unpublish post`
      message.error(errorMsg)
    },
  })

  const deleteCategoryMutation = useMutation({
    mutationFn: (id: string) => blogCategoriesApi.delete(workspaceId, { id }),
    onSuccess: () => {
      message.success(t`Category deleted successfully`)
      queryClient.invalidateQueries({ queryKey: ['blog-categories', workspaceId] })
      setDeleteCategoryModalOpen(false)
      // Navigate to all posts after deletion
      navigate({
        search: (prev) => ({ ...prev, category_id: undefined }),
      })
    },
    onError: (error: Error) => {
      const errorMsg = error?.message || t`Failed to delete category`
      message.error(errorMsg)
    },
  })

  // Get the current workspace
  const workspace = workspaces.find((w) => w.id === workspaceId)

  // Early return after all hooks
  if (!workspace) {
    return null
  }

  // Find the selected category
  const selectedCategory = categoryId
    ? (categoriesData?.categories ?? []).find((c) => c.id === categoryId)
    : null

  const handleEdit = (post: BlogPost) => {
    setEditingPost(post)
    setDrawerOpen(true)
  }

  const handleDelete = (post: BlogPost) => {
    setPostToDelete(post)
    setDeleteModalOpen(true)
  }

  const handlePublish = (post: BlogPost) => {
    setPostToPublish(post)
    setPublishModalOpen(true)
  }

  const handleCreateNew = () => {
    setEditingPost(null)
    setDrawerOpen(true)
  }

  const handleDrawerClose = () => {
    setDrawerOpen(false)
    setEditingPost(null)
  }

  const handleStatusChange = (value: string | number) => {
    navigate({
      search: (prev) => ({ ...prev, status: value as BlogPostStatus }),
    })
  }

  const getCategoryName = (categoryId?: string | null) => {
    if (!categoryId) return t`Uncategorized`
    const category = (categoriesData?.categories ?? []).find((c) => c.id === categoryId)
    return category?.settings.name || t`Unknown`
  }

  const getCategorySlug = (categoryId?: string | null) => {
    if (!categoryId) return null
    const category = (categoriesData?.categories ?? []).find((c) => c.id === categoryId)
    return category?.slug || null
  }

  const getBlogPostUrl = (post: BlogPost) => {
    const baseUrl =
      workspace?.settings?.custom_endpoint_url || window.API_ENDPOINT || 'https://example.com'
    const categorySlug = getCategorySlug(post.category_id) || 'uncategorized'
    return `${baseUrl}/${categorySlug}/${post.slug}`
  }

  const handleOpenPost = (post: BlogPost) => {
    const url = getBlogPostUrl(post)
    window.open(url, '_blank')
  }

  const columns: TableColumnType<BlogPost>[] = [
    {
      title: t`Title`,
      dataIndex: ['settings', 'title'],
      key: 'title',
      render: (title: string, record: BlogPost) => (
        <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
          <div>
            <div className="font-medium break-words">{title}</div>
            {compact && (
              <div className="my-1">
                <PostStatusTag post={record} />
              </div>
            )}
            <div className="text-xs text-gray-500 mt-1">
              <code className="break-all">{record.slug}</code>
            </div>
          </div>
          {!compact && record.settings.featured_image_url && (
            <Popover
              content={
                <img
                  src={record.settings.featured_image_url}
                  alt=""
                  onError={(e) => {
                    e.currentTarget.hidden = true
                  }}
                  style={{ maxWidth: 400, maxHeight: 300, objectFit: 'contain' }}
                />
              }
              trigger="hover"
              placement="right"
            >
              <img
                src={record.settings.featured_image_url}
                alt=""
                onError={(e) => {
                  e.currentTarget.hidden = true
                }}
                style={{
                  height: 40,
                  objectFit: 'cover',
                  borderRadius: 4,
                  cursor: 'pointer',
                  marginLeft: 12,
                }}
              />
            </Popover>
          )}
        </div>
      ),
    },
    ...(categoryId
      ? []
      : [
          {
            title: t`Category`,
            dataIndex: 'category_id',
            key: 'category_id',
            render: (categoryId?: string | null) => (
              <span className="text-sm">{getCategoryName(categoryId)}</span>
            ),
          },
        ]),
    {
      title: t`Status`,
      key: 'status',
      render: (_: unknown, record: BlogPost) => (
        <div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
          <PostStatusTag post={record} />
          <MissingMetaTagsWarning seo={record.settings.seo} />
        </div>
      ),
    },
    {
      title: t`Published`,
      dataIndex: 'published_at',
      key: 'published_at',
      render: (publishedAt: string | null) => {
        if (!publishedAt) return <span className="text-gray-400">—</span>

        const timezone = workspace?.settings?.timezone || 'UTC'
        const dateInTz = dayjs(publishedAt).tz(timezone)
        const formattedDate = dateInTz.format('MMM D, YYYY HH:mm')
        const now = dayjs()
        const publishDate = dayjs(publishedAt)
        const isFuture = publishDate.isAfter(now)

        if (isFuture) {
          const daysUntil = publishDate.diff(now, 'day')
          const displayText =
            daysUntil === 0
              ? t`Scheduled today`
              : t`Scheduled in ${daysUntil} ${daysUntil === 1 ? 'day' : 'days'}`

          return (
            <Tooltip title={`${formattedDate} ${timezone}`}>
              <span className="text-blue-600">{displayText}</span>
            </Tooltip>
          )
        }

        const relativeTime = publishDate.fromNow()
        return (
          <Tooltip title={`${formattedDate} ${timezone}`}>
            <span>{relativeTime}</span>
          </Tooltip>
        )
      },
    },
    {
      title: t`Updated`,
      dataIndex: 'updated_at',
      key: 'updated_at',
      render: (date: string) => dayjs(date).format('MMM D, YYYY'),
    },
    {
      title: t`Actions`,
      key: 'actions',
      width: compact ? 106 : 150,
      render: (_: unknown, record: BlogPost) => (
        <Space size={compact ? 0 : 'small'} wrap>
          {record.published_at && (
            <Tooltip title={t`Open on web`} placement="left">
              <Button
                type="text"
                size="small"
                icon={<FontAwesomeIcon icon={faExternalLinkAlt} style={{ opacity: 0.7 }} />}
                onClick={() => handleOpenPost(record)}
              />
            </Tooltip>
          )}
          {permissions?.blog?.write && (
            <>
              {record.published_at ? (
                <Popconfirm
                  title={t`Unpublish post`}
                  description={t`Are you sure you want to unpublish this post?`}
                  onConfirm={() => unpublishMutation.mutate(record.id)}
                  okText={t`Yes`}
                  cancelText={t`No`}
                >
                  <Tooltip title={t`Unpublish`} placement="left">
                    <Button
                      type="text"
                      size="small"
                      icon={<FontAwesomeIcon icon={faEyeSlash} style={{ opacity: 0.7 }} />}
                      loading={unpublishMutation.isPending}
                    />
                  </Tooltip>
                </Popconfirm>
              ) : (
                <Tooltip title={t`Publish`} placement="left">
                  <Button type="primary" size="small" onClick={() => handlePublish(record)}>
                    {t`Publish`}
                  </Button>
                </Tooltip>
              )}
              <Tooltip title={t`Delete`}>
                <Button
                  type="text"
                  size="small"
                  icon={<FontAwesomeIcon icon={faTrashCan} style={{ opacity: 0.7 }} />}
                  onClick={() => handleDelete(record)}
                />
              </Tooltip>
              <Tooltip title={t`Edit`}>
                <Button
                  type="text"
                  size="small"
                  icon={<FontAwesomeIcon icon={faPenToSquare} style={{ opacity: 0.7 }} />}
                  onClick={() => handleEdit(record)}
                />
              </Tooltip>
            </>
          )}
        </Space>
      ),
    },
  ]

  useEffect(() => {
    if (data && page > 1 && !data.posts?.length)
      setPage(Math.max(1, Math.ceil(data.total_count / pageSize)))
  }, [data, page])
  const hasPosts = isLoading || !!data?.posts?.length

  const getEmptyDescription = () => {
    if (query || status === 'scheduled') return t`No results found`
    if (status === 'draft') return t`No draft posts`
    if (status === 'published') return t`No published posts`
    if (categoryId) return t`No posts in this category`
    return t`No posts yet`
  }

  return (
    <div>
      <div className="flex justify-between items-start mb-6">
        <div>
          <Title level={4} className="!mb-2">
            {selectedCategory ? selectedCategory.settings.name : t`All Posts`}
          </Title>
          <Paragraph className="!mb-0 text-gray-600">
            {selectedCategory
              ? t`Posts in ${selectedCategory.settings.name}`
              : t`Create and manage your blog content`}
          </Paragraph>
        </div>
        {permissions?.blog?.write && (
          <Button type="primary" icon={<PlusOutlined />} onClick={handleCreateNew}>
            {t`New Post`}
          </Button>
        )}
      </div>

      <div className="mb-4 flex flex-wrap items-center justify-between gap-3">
        <div className="overflow-x-auto">
          <Segmented
            value={status}
            onChange={handleStatusChange}
            options={[
              { label: t`All Posts`, value: 'all' },
              { label: t`Drafts`, value: 'draft' },
              { label: t`Scheduled`, value: 'scheduled' },
              { label: t`Published`, value: 'published' },
            ]}
          />
        </div>
        <Input
          aria-label={t`Search`}
          placeholder={t`Search`}
          value={title}
          allowClear
          maxLength={200}
          onChange={(event) => setTitle(event.target.value)}
          style={{ maxWidth: 300 }}
        />
      </div>

      {hasPosts ? (
        <Card styles={{ body: { padding: compact ? 6 : 20 } }}>
          <Table
            columns={
              compact
                ? columns.filter((column) => column.key === 'title' || column.key === 'actions')
                : columns
            }
            size={compact ? 'small' : 'middle'}
            dataSource={data?.posts}
            loading={isLoading}
            rowKey="id"
            scroll={compact ? undefined : { x: 800 }}
            pagination={{
              current: page,
              total: data?.total_count,
              pageSize,
              onChange: setPage,
              showSizeChanger: false,
              showTotal: (total) => t`Total ${total} posts`,
            }}
          />
        </Card>
      ) : (
        <Card>
          <Empty description={getEmptyDescription()} />
        </Card>
      )}

      <PostDrawer
        open={drawerOpen}
        onClose={handleDrawerClose}
        post={editingPost}
        workspace={workspace}
        initialCategoryId={categoryId}
      />

      <DeletePostModal
        open={deleteModalOpen}
        post={postToDelete}
        onConfirm={() => postToDelete && deleteMutation.mutate(postToDelete.id)}
        onCancel={() => {
          setDeleteModalOpen(false)
          setPostToDelete(null)
        }}
        loading={deleteMutation.isPending}
      />

      <CategoryDrawer
        open={categoryDrawerOpen}
        onClose={() => setCategoryDrawerOpen(false)}
        category={selectedCategory || null}
        workspaceId={workspaceId}
      />

      <DeleteCategoryModal
        open={deleteCategoryModalOpen}
        category={selectedCategory || null}
        onConfirm={() => selectedCategory && deleteCategoryMutation.mutate(selectedCategory.id)}
        onCancel={() => setDeleteCategoryModalOpen(false)}
        loading={deleteCategoryMutation.isPending}
      />

      <PublishModal
        post={postToPublish}
        visible={publishModalOpen}
        onClose={() => {
          setPublishModalOpen(false)
          setPostToPublish(null)
        }}
        workspaceId={workspaceId}
        workspace={workspace}
      />
    </div>
  )
}
