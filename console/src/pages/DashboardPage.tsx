import { useEffect, useState } from 'react'
import { api } from '../services/api/client'
import { App, Card, Typography, Button, Empty } from 'antd'
import { PlusOutlined } from '@ant-design/icons'
import { useAuth } from '../contexts/AuthContext'
import { useNavigate } from '@tanstack/react-router'
import { MainLayout, MainLayoutSidebar } from '../layouts/MainLayout'
import { isRootUser } from '../services/api/auth'
import { useLingui } from '@lingui/react/macro'
import { ReleaseNotices } from '../components/ReleaseNotices'
import { AccountSecurity } from '../components/AccountSecurity'
import { SystemSettingsDrawer } from '../components/settings/SystemSettingsDrawer'

const { Text } = Typography

export function DashboardPage() {
  const { t } = useLingui()
  const { workspaces, user, refreshWorkspaces } = useAuth()
  const { message } = App.useApp()
  const [joining, setJoining] = useState('')
  type Invitation = { id: string; name: string; workspace_id: string }
  const [pending, setPending] = useState<Invitation[]>([])
  useEffect(() => {
    let current = true
    setPending([])
    if (user?.email)
      api
        .get<
          Invitation[] | { invitations: (Omit<Invitation, 'name'> & { workspace_name: string })[] }
        >('/api/workspaces.pendingInvitations')
        .then((rows) => {
          if (current)
            setPending(
              Array.isArray(rows)
                ? rows
                : rows.invitations.map((row) => ({ ...row, name: row.workspace_name }))
            )
        })
        .catch(() => {})
    return () => {
      current = false
    }
  }, [user?.email])
  async function join(id: string) {
    setJoining(id)
    try {
      const result = await api.post<{ workspace_id: string }>('/api/workspaces.joinInvitation', {
        invitation_id: id
      })
      setPending((old) => old.filter((item) => item.id !== id))
      await refreshWorkspaces()
      handleWorkspaceClick(result.workspace_id)
    } catch {
      message.error(t`Failed to accept invitation`)
    } finally {
      setJoining('')
    }
  }
  const navigate = useNavigate()

  const handleWorkspaceClick = (workspaceId: string) => {
    navigate({
      to: '/console/workspace/$workspaceId',
      params: { workspaceId }
    })
  }

  const handleCreateWorkspace = () => {
    navigate({ to: '/console/workspace/create' })
  }

  return (
    <MainLayout>
      <MainLayoutSidebar
        title={t`Select workspace`}
        extra={
          isRootUser(user?.email) ? (
            <div style={{ display: 'flex', gap: '8px' }}>
              <SystemSettingsDrawer />
              <Button
                type="primary"
                ghost
                icon={<PlusOutlined />}
                onClick={handleCreateWorkspace}
                style={{ padding: '4px', lineHeight: 1 }}
              />
            </div>
          ) : undefined
        }
      >
        <AccountSecurity />
        {user?.id && <ReleaseNotices key={user.id} user={user.id} />}
        {pending.map((item) => (
          <Card size="small" key={item.id} style={{ marginBottom: 12 }}>
            <div
              style={{
                display: 'flex',
                gap: 12,
                alignItems: 'center',
                justifyContent: 'space-between'
              }}
            >
              <Text>
                {t`You've been invited to join`} <strong>{item.name}</strong>
              </Text>
              <Button
                type="primary"
                loading={joining === item.id}
                disabled={!!joining}
                onClick={() => join(item.id)}
              >{t`Join`}</Button>
            </div>
          </Card>
        ))}
        {workspaces.length === 0 && !pending.length ? (
          <Empty description={t`No workspaces`} style={{ margin: '24px 0' }} />
        ) : (
          <div style={{ display: 'flex', flexDirection: 'column', gap: '12px' }}>
            {workspaces.map((workspace) => (
              <Card
                key={workspace.id}
                hoverable
                size="small"
                onClick={() => handleWorkspaceClick(workspace.id)}
                style={{ marginBottom: '8px' }}
              >
                <div style={{ display: 'flex', alignItems: 'center', gap: '8px' }}>
                  <div
                    style={{
                      width: '32px',
                      height: '32px',
                      display: 'flex',
                      alignItems: 'center',
                      justifyContent: 'center',
                      background: workspace.settings.logo_url ? '#f5f5f5' : '#e6f7ff',
                      borderRadius: '4px',
                      overflow: 'hidden'
                    }}
                  >
                    {workspace.settings.logo_url ? (
                      <img
                        alt={workspace.name}
                        src={workspace.settings.logo_url}
                        style={{
                          maxWidth: '100%',
                          maxHeight: '100%',
                          objectFit: 'contain'
                        }}
                      />
                    ) : (
                      <Typography.Text strong style={{ color: '#1890ff' }}>
                        {workspace.name.substring(0, 2).toUpperCase()}
                      </Typography.Text>
                    )}
                  </div>
                  <div>
                    <div style={{ fontWeight: 500 }}>{workspace.name}</div>
                    <Text type="secondary" style={{ fontSize: '11px' }} ellipsis>
                      {t`ID:`} {workspace.id}
                    </Text>
                  </div>
                </div>
              </Card>
            ))}
          </div>
        )}
      </MainLayoutSidebar>
    </MainLayout>
  )
}
