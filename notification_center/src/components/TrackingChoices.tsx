import { useEffect, useRef, useState } from 'react'
import { parseNotificationCenterParams, updateContactPreferences } from '../api/notification_center'
import type { ContactPreferencesResponse } from '../api/notification_center'
import { Button } from './ui/button'

export default function TrackingChoices({
  data,
  t
}: {
  data: ContactPreferencesResponse
  t: (key: string) => string
}) {
  const dialog = useRef<HTMLDialogElement>(null)
  const policy = data.email_tracking!
  const params = parseNotificationCenterParams()
  const [optOut, setOptOut] = useState(params?.action === 'tracking_optout')
  const [saved, setSaved] = useState([
    data.contact.tracking_opens_consent,
    data.contact.tracking_clicks_consent
  ])
  const [busy, setBusy] = useState(false)
  const [status, setStatus] = useState('')
  const enabled = [policy.opens_enabled, policy.clicks_enabled]
  const labels = [t('opens'), t('clicks')]
  const active = enabled.map(
    (on, i) => on && (saved[i] ? saved[i] === 'granted' : policy.unknown_consent === 'track')
  )
  const [choices, setChoices] = useState(active)
  useEffect(() => {
    if (params?.action === 'tracking' || params?.action === 'tracking_optout')
      dialog.current?.showModal()
  }, [params?.action])
  async function save() {
    if (!params || busy) return
    setBusy(true)
    setStatus('')
    const next = choices.map((choice, i) =>
      optOut ? 'denied' : !enabled[i] ? saved[i] : choice ? 'granted' : 'denied'
    )
    try {
      await updateContactPreferences({
        workspace_id: params.wid,
        email: params.email,
        email_hmac: params.email_hmac,
        tracking_opens_consent: next[0],
        tracking_clicks_consent: next[1]
      })
      setSaved(next)
      setStatus('savedChoices')
      dialog.current?.close()
    } catch {
      setStatus('error')
    } finally {
      setBusy(false)
    }
  }
  return (
    <div className="mb-6">
      <button
        className="text-sm underline underline-offset-4 text-left"
        onClick={() => {
          setStatus('')
          setOptOut(false)
          setChoices(active)
          dialog.current?.showModal()
        }}
      >
        {t('emailTracking')} · {labels.filter((_, i) => active[i]).join(', ') || t('off')}
      </button>
      <span role="status" className="ml-2 text-sm">
        {status === 'savedChoices' && t(status)}
      </span>
      <dialog
        ref={dialog}
        aria-labelledby="tracking-title"
        className="m-auto w-[min(90vw,26rem)] rounded-md p-5 backdrop:bg-black/40"
        onCancel={(e) => {
          if (busy) e.preventDefault()
        }}
      >
        <h2 className="font-semibold mb-4" id="tracking-title">
          {t(optOut ? 'stopTracking' : 'emailTracking')}
        </h2>
        {labels.map((label, i) => (
          <label className="flex items-center gap-3 py-2" key={label}>
            <input
              type="checkbox"
              checked={!optOut && choices[i]}
              disabled={busy || optOut || !enabled[i]}
              onChange={() => setChoices(choices.map((v, j) => (i === j ? !v : v)))}
            />
            {label}
          </label>
        ))}
        {status === 'error' && <p role="alert">{t('error')}</p>}
        <div className="mt-4 flex flex-wrap gap-2">
          <Button disabled={busy} onClick={save}>
            {t(busy ? 'processing' : optOut ? 'stopTracking' : 'saveChoices')}
          </Button>
          <Button disabled={busy} variant="outline" onClick={() => dialog.current?.close()}>
            {t('cancel')}
          </Button>
        </div>
      </dialog>
    </div>
  )
}
