import { Form, Button, Card, App, Spin, Typography } from 'antd'
import { ApiError } from '../services/api/errors'
import { useAuth } from '../contexts/AuthContext'
import { useNavigate, useSearch } from '@tanstack/react-router'
import { useState, useEffect } from 'react'
import { workspaceService } from '../services/api/workspace'
import { SignInProof, type Challenge } from '../components/AccountSecurity'
import { MainLayout } from '../layouts/MainLayout'
import type { VerifyInvitationTokenResponse } from '../services/api/types'
import { useLingui } from '@lingui/react/macro'

const { Title, Text } = Typography

export function AcceptInvitationPage() {
  const { t } = useLingui()
  const [challenge, setChallenge] = useState<Challenge>()
  const { signin, user } = useAuth()
  const navigate = useNavigate()
  const search = useSearch({ from: '/console/accept-invitation' })
  const [loading, setLoading] = useState(true)
  const [accepting, setAccepting] = useState(false)
  const [accepted, setAccepted] = useState(false)
  const [invitationData, setInvitationData] = useState<VerifyInvitationTokenResponse | null>(null)
  const [error, setError] = useState<string | null>(null)
  const { message } = App.useApp()

  // Get token from URL parameter
  const token = search.token as string

  useEffect(() => {
    // Don't verify token again if invitation has already been accepted
    if (accepted) {
      return
    }

    if (!token) {
      setError(t`Invalid invitation link: missing token`)
      setLoading(false)
      return
    }

    let active = true
    setInvitationData(null)

    // Verify the invitation token
    const verifyToken = async () => {
      try {
        setLoading(true)
        const response = await workspaceService.verifyInvitationToken(token)
        if (!active) return
        setInvitationData(response)
        setError(null)
      } catch (error) {
        if (active)
          setError(
            error instanceof ApiError && [400, 401, 404, 410].includes(error.status)
              ? t`This invitation link is invalid or has expired.`
              : t`Failed to accept invitation`,
          )
      } finally {
        if (active) setLoading(false)
      }
    }

    verifyToken()
    return () => {
      active = false
    }
  }, [token, accepted, t])

  const handleAcceptInvitation = async () => {
    if (!token || !invitationData) return

    try {
      setAccepting(true)
      const response = await workspaceService.acceptInvitation(token)

      // Mark invitation as accepted immediately to prevent re-verification
      setAccepted(true)

      if (response.challenge_token) {
        setChallenge(response)
        return
      }
      // Sign in the user with the returned token
      await signin(response.token)

      message.success(t`Invitation accepted successfully! Welcome to the workspace.`)

      // Navigate to the dashboard
      setTimeout(() => {
        navigate({ to: '/console' })
      }, 100)
    } catch (error: unknown) {
      const errorMessage = error instanceof Error ? error.message : t`Failed to accept invitation`
      message.error(errorMessage)
      setError(errorMessage)
    } finally {
      setAccepting(false)
    }
  }

  const handleDecline = () => {
    navigate({ to: user ? '/console' : '/console/signin' })
  }

  if (challenge)
    return (
      <MainLayout>
        <SignInProof challenge={challenge} />
      </MainLayout>
    )
  if (loading) {
    return (
      <MainLayout>
        <div className="flex items-center justify-center h-[calc(100vh-48px)]">
          <Card style={{ width: 500, textAlign: 'center' }}>
            <Spin size="large" />
            <div style={{ marginTop: 16 }}>
              <Text>{t`Verifying invitation...`}</Text>
            </div>
          </Card>
        </div>
      </MainLayout>
    )
  }

  if (error || !invitationData) {
    return (
      <MainLayout>
        <div className="flex items-center justify-center h-[calc(100vh-48px)]">
          <Card style={{ width: 500 }}>
            <div style={{ textAlign: 'center', marginBottom: 24 }}>
              <Title level={3} type="danger">
                {t`Invalid Invitation`}
              </Title>
              <Text type="secondary">
                {error || t`This invitation link is invalid or has expired.`}
              </Text>
            </div>
            <Button
              type="primary"
              block
              onClick={() => navigate({ to: user ? '/console' : '/console/signin' })}
            >
              {user ? t`Dashboard` : t`Go to Sign In`}
            </Button>
          </Card>
        </div>
      </MainLayout>
    )
  }

  return (
    <MainLayout>
      <div className="flex items-center justify-center h-[calc(100vh-48px)]">
        <Card style={{ width: 500 }}>
          <div style={{ textAlign: 'center', marginBottom: 24 }}>
            <Title level={3}>{t`Workspace Invitation`}</Title>
            <Text type="secondary">
              {t`You've been invited to join`} <strong>{invitationData.workspace.name}</strong>
            </Text>
          </div>

          <div
            style={{ marginBottom: 24, padding: 16, backgroundColor: '#f5f5f5', borderRadius: 8 }}
          >
            <div style={{ marginBottom: 8 }}>
              <Text strong>{t`Workspace:`}</Text> {invitationData.workspace.name}
            </div>
            <div style={{ marginBottom: 8 }}>
              <Text strong>{t`Email:`}</Text> {invitationData.invitation.email}
            </div>
            <div>
              <Text strong>{t`Expires:`}</Text>{' '}
              {new Date(invitationData.invitation.expires_at).toLocaleDateString(document.documentElement.lang || undefined)}
            </div>
          </div>

          <Form layout="vertical">
            <Form.Item style={{ marginBottom: 12 }}>
              <Button
                type="primary"
                block
                size="large"
                loading={accepting}
                onClick={handleAcceptInvitation}
              >
                {t`Accept Invitation`}
              </Button>
            </Form.Item>
            <Form.Item style={{ marginBottom: 0 }}>
              <Button block onClick={handleDecline} disabled={accepting}>
                {t`Decline`}
              </Button>
            </Form.Item>
          </Form>
        </Card>
      </div>
    </MainLayout>
  )
}
