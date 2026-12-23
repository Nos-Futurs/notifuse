import { useState } from 'react'
import { useLingui } from '@lingui/react/macro'
import { Alert, Button, Flex, Input, Modal, Typography } from 'antd'
import {
  templatesApi,
  type CompileTemplateRequest,
  type CompileTemplateResponse,
} from '../../services/api/template'
export function TextPreview({ response }: { response: CompileTemplateResponse }) {
  const { t } = useLingui()
  return (
    <>
      {response.text_error && <Alert showIcon type="warning" message={response.text_error} />}
      <Typography.Text type="secondary">
        {response.text_source === 'custom' ? t`Custom` : t`Automatic`}
      </Typography.Text>
      <pre style={{ whiteSpace: 'pre-wrap', overflowWrap: 'anywhere', maxWidth: '100%' }}>
        {response.text}
      </pre>
    </>
  )
}

export function TextEditor({
  value,
  onChange,
  source,
}: {
  value?: string
  onChange: (text: string) => void
  source: CompileTemplateRequest
}) {
  const { t } = useLingui()
  const [open, setOpen] = useState(false)
  const [draft, setDraft] = useState('')
  const [preview, setPreview] = useState<CompileTemplateResponse>()
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const bytes = new TextEncoder().encode(draft).length
  async function render(seed = false) {
    setBusy(true)
    setError('')
    setPreview(undefined)
    try {
      const response = await templatesApi.compile({
        ...source,
        preserve_liquid: seed,
        text: seed ? undefined : draft,
      })
      if (response.error) setError(response.error.message)
      else if (seed) setDraft(response.text ?? '')
      else setPreview(response)
    } catch (e) {
      setError(e instanceof Error ? e.message : t`Connection failed`)
    } finally {
      setBusy(false)
    }
  }
  return (
    <>
      <Button
        onClick={() => {
          setOpen(true)
          setDraft(value || '')
          setError('')
          setPreview(undefined)
        }}
      >{t`Text version`}</Button>
      <Modal
        open={open}
        title={t`Text version`}
        width={740}
        okText={t`Done`}
        okButtonProps={{ disabled: busy || bytes > 65536 }}
        onOk={() => {
          onChange(draft)
          setOpen(false)
        }}
        onCancel={() => setOpen(false)}
      >
        <Typography.Paragraph>{t`Leave this blank to generate text from the email. Custom links are not tracked. Keep the unsubscribe link in marketing emails.`}</Typography.Paragraph>
        <Typography.Paragraph code copyable>
          {'{{ unsubscribe_url }}'}
        </Typography.Paragraph>
        <Input.TextArea
          aria-label={t`Text version`}
          value={draft}
          disabled={busy}
          status={bytes > 65536 ? 'error' : undefined}
          autoSize={{ minRows: 7, maxRows: 14 }}
          onChange={(e) => {
            setDraft(e.target.value)
            setPreview(undefined)
            setError('')
          }}
        />
        <Flex wrap="wrap" align="center" gap={8} style={{ marginBlock: 12 }}>
          <Button
            disabled={busy || !!draft}
            onClick={() => render(true)}
          >{t`Start from automatic text`}</Button>
          <Button
            disabled={busy || bytes > 65536}
            onClick={() => render()}
            aria-label={t`Preview`}
            loading={busy}
          >{t`Preview`}</Button>
          <Typography.Text type={bytes > 65536 ? 'danger' : 'secondary'}>
            {bytes} / 65536 B
          </Typography.Text>
        </Flex>
        {error && <Alert type="error" message={error} />}
        {preview && <TextPreview response={preview} />}
      </Modal>
    </>
  )
}
