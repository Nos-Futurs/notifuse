import { Form, Switch, Select } from 'antd'
import { useLingui } from '@lingui/react/macro'
export function TrackingFields() {
  const { t } = useLingui()
  return (
    <>
      <div className="flex flex-wrap gap-x-10">
        <Form.Item
          name={['email_tracking', 'opens_enabled']}
          label={t`Track opens`}
          valuePropName="checked"
        >
          <Switch />
        </Form.Item>
        <Form.Item
          name={['email_tracking', 'clicks_enabled']}
          label={t`Track clicks`}
          valuePropName="checked"
        >
          <Switch />
        </Form.Item>
      </div>
      <Form.Item
        name={['email_tracking', 'unknown_consent']}
        label={t`Contacts without recorded consent`}
      >
        <Select
          options={[
            { value: 'track', label: t`Use workspace settings` },
            { value: 'no_track', label: t`Do not track` }
          ]}
        />
      </Form.Item>
    </>
  )
}
