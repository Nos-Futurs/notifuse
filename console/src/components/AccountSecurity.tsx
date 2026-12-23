import { useState, useEffect } from 'react'
import {
  App,
  Button,
  Card,
  Drawer,
  Form,
  Input,
  QRCode,
  Space,
  Spin,
  Tag,
  Typography
} from 'antd'
import { useLingui } from '@lingui/react/macro'
const api = {
 get: async <T,>(path:string) => (await import('../services/api/client')).api.get<T>(path),
 post: async <T,>(path:string,data:unknown) => (await import('../services/api/client')).api.post<T>(path,data)
}
import { useAuth } from '../contexts/AuthContext'
import { useNavigate } from '@tanstack/react-router'

export interface Challenge {
  challenge_token?: string
  secret?: string
  otpauth_uri?: string
}
interface Status {
  enabled: boolean
  recovery_codes_remaining: number
  require_two_factor: boolean
  environment_locked: boolean
}
interface Result {
  token?: string
  recovery_codes?: string[]
}
const endpoint = '/api/user.twoFactor.'
function Setup({ seed }: { seed: Challenge }) {
  const { t } = useLingui()
  if (!seed.otpauth_uri) return null
  return (
    <>
      <p>{t`Scan with your authenticator app or enter the key manually.`}</p>
      <QRCode className="mx-auto my-4" value={seed.otpauth_uri} size={188} />
      <Typography.Paragraph className="break-all font-mono" copyable>
        {seed.secret}
      </Typography.Paragraph>
    </>
  )
}

function Codes({ codes, done }: { codes: string[]; done: () => void }) {
  const { t } = useLingui()
  return (
    <>
      <p>{t`Save these recovery codes somewhere safe. Each works once.`}</p>
      <Typography.Paragraph
        className="bg-gray-50 rounded p-3 whitespace-pre-wrap break-all font-mono text-sm"
        copyable={{ text: codes.join('\n') }}
      >
        {codes.join('\n')}
      </Typography.Paragraph>
      <Button type="primary" onClick={done}>{t`I saved my codes`}</Button>
    </>
  )
}
function proof(value: string) {
  const code = value.trim()
  return /^\d{6}$/.test(code) ? { code } : { recovery_code: code }
}
function ProofField({ setup }: { setup?: boolean }) {
  const { t } = useLingui()
  return (
    <Form.Item
      name="proof"
      label={setup ? t`Authenticator code` : t`Authenticator or recovery code`}
      rules={[{ required: true, whitespace: true }]}
    >
      <Input
        autoComplete="one-time-code"
        inputMode={setup ? 'numeric' : 'text'}
        maxLength={64}
        autoCapitalize="off"
        spellCheck={false}
      />
    </Form.Item>
  )
}

export function SignInProof({ challenge }: { challenge: Challenge }) {
  const { t } = useLingui()
  const { message } = App.useApp()
  const { signin } = useAuth()
  const navigate = useNavigate()
  const [busy, setBusy] = useState(false)
  const [result, setResult] = useState<Result>()
  async function finish(token: string) {
    await signin(token)
    await navigate({ to: '/console' })
  }
  async function verify({ proof: input }: { proof: string }) {
    setBusy(true)
    try {
      const reply = await api.post<Result>(endpoint + 'verify', {
        ...proof(input),
        challenge_token: challenge.challenge_token
      })
      if (!reply.token) throw new Error(t`Failed to verify code`)
      if (reply.recovery_codes?.length) setResult(reply)
      else await finish(reply.token)
    } catch (e) {
      message.error((e as Error).message)
    } finally {
      setBusy(false)
    }
  }
  return (
    <div className="flex items-center justify-center min-h-screen px-4 py-8">
      <Card title={t`Two-factor authentication`} className="w-full max-w-sm">
        {result?.recovery_codes ? (
          <Codes
            codes={result.recovery_codes}
            done={() => finish(result.token!)}
          />
        ) : (
          <>
            <Setup seed={challenge} />
            <Form layout="vertical" onFinish={verify}>
              <ProofField setup={!!challenge.secret} />
              <Button
                block
                loading={busy}
                type="primary"
                htmlType="submit"
              >{t`Sign In`}</Button>
            </Form>
            <Button
              block
              type="link"
              href="/console/signin"
            >{t`Cancel`}</Button>
          </>
        )}
      </Card>
    </div>
  )
}

export function AccountSecurity({ admin = false }: { admin?: boolean }) {
  const { t } = useLingui()
  const { message } = App.useApp()
  const [open, setOpen] = useState(false)
  const [busy, setBusy] = useState(false)
  const [status, setStatus] = useState<Status>()
  const [seed, setSeed] = useState<Challenge>()
  const [codes, setCodes] = useState<string[]>()
  const [action, setAction] = useState('')
  const [form] = Form.useForm()
  const title = admin ? t`Security` : t`Account security`
  useEffect(() => {
    if (!open) return
    let active = true
    api
      .get<Status>(endpoint + 'status')
      .then((s) => {
        if (active) setStatus(s)
      })
      .catch((e) => {
        if (active) {
          setOpen(false)
          message.error(e.message)
        }
      })
    return () => {
      active = false
    }
  }, [open, message])
  function clear() {
    setAction('')
    setSeed(undefined)
    setCodes(undefined)
    form.resetFields()
  }
  function close() {
    clear()
    setStatus(undefined)
    setOpen(false)
  }
  async function setup() {
    setBusy(true)
    try {
      setSeed(await api.post<Challenge>(endpoint + 'setup', {}))
      setAction('enable')
    } catch (e) {
      message.error((e as Error).message)
    } finally {
      setBusy(false)
    }
  }
  async function submit(values: { proof: string; email?: string }) {
    setBusy(true)
    try {
      const reply = await api.post<Result>(
        action === 'reset' ? '/api/users.resetTwoFactor' : endpoint + action,
        {
          ...proof(values.proof),
          email: values.email,
          require_two_factor:
            action === 'policy' ? !status?.require_two_factor : undefined
        }
      )
      clear()
      if (reply.recovery_codes?.length) setCodes(reply.recovery_codes)
      else message.success(t`Saved`)
      setStatus(await api.get<Status>(endpoint + 'status'))
    } catch (e) {
      message.error((e as Error).message)
    } finally {
      setBusy(false)
    }
  }
  const actions: Record<string, string> = {
    enable: t`Set up authenticator`,
    disable: t`Disable two-factor authentication`,
    regenerateRecoveryCodes: t`Replace recovery codes`,
    reset: t`Reset another account`,
    policy: status?.require_two_factor
      ? t`Stop requiring two-factor authentication`
      : t`Require two-factor authentication`
  }
  return (
    <>
      <Button type={admin ? 'default' : 'text'} onClick={() => setOpen(true)}>
        {title}
      </Button>
      <Drawer
        title={title}
        open={open}
        size={440}
        onClose={close}
        closable={!codes}
        keyboard={!codes}
        mask={{ closable: !codes }}
        destroyOnHidden
      >
        {!status ? (
          <Spin />
        ) : codes ? (
          <Codes codes={codes} done={clear} />
        ) : (
          <>
            <div className="mb-5 flex flex-wrap items-center gap-2">
              <strong>{t`Two-factor authentication`}</strong>
              <Tag color={status.enabled ? 'green' : 'default'}>
                {status.enabled ? t`Enabled` : t`Disabled`}
              </Tag>
            </div>
            {status.enabled && (
              <p>
                {t`Recovery codes remaining`} ·{' '}
                {status.recovery_codes_remaining}
              </p>
            )}
            {action ? (
              <Form
                form={form}
                onFinish={submit}
                layout="vertical"
                className="!mt-5"
              >
                <Setup seed={seed ?? {}} />
                {action === 'enable' && (
                  <p>{t`Other sessions will be signed out.`}</p>
                )}
                {action === 'reset' && (
                  <Form.Item
                    name="email"
                    label={t`Email`}
                    rules={[{ type: 'email', required: true }]}
                  >
                    <Input />
                  </Form.Item>
                )}
                <ProofField setup={!!seed} />
                <Space wrap>
                  <Button
                    loading={busy}
                    htmlType="submit"
                    type="primary"
                    danger={['reset', 'disable'].includes(action)}
                  >
                    {actions[action]}
                  </Button>
                  <Button onClick={clear}>{t`Cancel`}</Button>
                </Space>
              </Form>
            ) : (
              <Space orientation="vertical" className="mt-4">
                {!status.enabled && (
                  <Button type="primary" loading={busy} onClick={setup}>
                    {actions.enable}
                  </Button>
                )}
                {status.enabled && !admin && (
                  <Button onClick={() => setAction('regenerateRecoveryCodes')}>
                    {actions.regenerateRecoveryCodes}
                  </Button>
                )}
                {status.enabled && !admin && !status.require_two_factor && (
                  <Button danger onClick={() => setAction('disable')}>
                    {actions.disable}
                  </Button>
                )}
                {admin && (
                  <>
                    <p>
                      {t`Require two-factor authentication`} ·{' '}
                      {status.require_two_factor ? t`Enabled` : t`Disabled`}
                    </p>
                    {!status.environment_locked && (
                      <Button
                        disabled={!status.enabled}
                        onClick={() => setAction('policy')}
                      >
                        {actions.policy}
                      </Button>
                    )}
                    <Button
                      disabled={!status.enabled}
                      onClick={() => setAction('reset')}
                    >
                      {actions.reset}
                    </Button>
                  </>
                )}
              </Space>
            )}
          </>
        )}
      </Drawer>
    </>
  )
}
