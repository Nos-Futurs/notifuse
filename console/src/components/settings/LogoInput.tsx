import { useState } from 'react'
import { Button, Form, Input, Image, App, Space } from 'antd'
import { SearchOutlined } from '@ant-design/icons'
import { useLingui } from '@lingui/react/macro'
import { workspaceService } from '../../services/api/workspace'

interface LogoInputProps {
  onDetected?: () => void
  name?: string
  label?: string
  placeholder?: string
  rules?: Array<{ type?: 'url'; message?: string }>
}

export function LogoInput({
  onDetected,
  name = 'logo_url',
  label,
  placeholder,
  rules,
}: LogoInputProps) {
  const { t } = useLingui()
  const [isDetectingIcon, setIsDetectingIcon] = useState(false)
  const { message } = App.useApp()
  const [form] = Form.useForm()

  const finalLabel = label ?? t`Logo URL`
  const finalPlaceholder = placeholder ?? 'https://example.com/logo.png'
  const finalRules = rules ?? [{ type: 'url' as const, message: t`Please enter a valid URL` }]

  // Get the form from context
  const formInstance = Form.useFormInstance() || form

  const handleDetectIcon = async () => {
    const website = formInstance.getFieldValue('website_url')
    if (!website) {
      message.error(t`Please enter a website URL first`)
      return
    }

    const initial = formInstance.getFieldValue(name)
    setIsDetectingIcon(true)
    try {
      const { iconUrl } = await workspaceService.detectFavicon(website)

      if (iconUrl) {
        const image = new window.Image()
        image.referrerPolicy = 'no-referrer'
        const loaded = await new Promise<boolean>((resolve) => {
          const timer = window.setTimeout(() => resolve(false), 8000)
          image.onload = () => {
            clearTimeout(timer)
            resolve(image.naturalWidth > 0 && image.naturalHeight > 0)
          }
          image.onerror = () => {
            clearTimeout(timer)
            resolve(false)
          }
          image.src = iconUrl
        })
        if (
          website !== formInstance.getFieldValue('website_url') ||
          initial !== formInstance.getFieldValue(name)
        )
          return
        if (!loaded) {
          message.warning(t`No icon found`)
          return
        }
        formInstance.setFieldsValue({ [name]: iconUrl })
        onDetected?.()
        message.success(t`Icon detected successfully`)
      } else {
        message.warning(t`No icon found`)
      }
    } catch (error: unknown) {
      console.error('Error detecting icon:', error)
      message.error(t`Failed to detect icon: ${(error as Error).message || error}`)
    } finally {
      setIsDetectingIcon(false)
    }
  }

  return (
    <Form.Item label={finalLabel}>
      <Space.Compact style={{ width: '100%' }}>
        <Form.Item noStyle shouldUpdate={(prev, current) => prev[name] !== current[name]}>
          {() => {
            const logoUrl = formInstance.getFieldValue(name)
            return logoUrl ? (
              <div
                style={{
                  width: 40,
                  height: 32,
                  display: 'flex',
                  alignItems: 'center',
                  justifyContent: 'center',
                  border: '1px solid #d9d9d9',
                  borderRight: 0,
                  borderRadius: '6px 0 0 6px',
                  background: '#fafafa',
                }}
              >
                <Image src={logoUrl} alt={t`Logo Preview`} height={24} preview={false} />
              </div>
            ) : null
          }}
        </Form.Item>
        <Form.Item name={name} noStyle rules={finalRules}>
          <Input placeholder={finalPlaceholder} style={{ flex: 1 }} />
        </Form.Item>
        <Button icon={<SearchOutlined />} onClick={handleDetectIcon} loading={isDetectingIcon}>
          {t`Detect from website URL`}
        </Button>
      </Space.Compact>
    </Form.Item>
  )
}
