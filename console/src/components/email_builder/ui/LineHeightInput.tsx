import React, { useState, useEffect } from 'react'
import { InputNumber, Segmented } from 'antd'
import { useLingui } from '@lingui/react/macro'

interface LineHeightInputProps {
  value?: string
  onChange: (value: string | undefined) => void
  placeholder?: string
}

const LineHeightInput: React.FC<LineHeightInputProps> = ({ value, onChange, placeholder }) => {
  const { t } = useLingui()
  const [numericValue, setNumericValue] = useState<number | undefined>()
  const resolvedPlaceholder = placeholder || t`Enter height`
  const [unit, setUnit] = useState<'px' | '%' | ''>('%')

  // Parse incoming value to extract number and unit
  useEffect(() => {
    /* eslint-disable react-hooks/set-state-in-effect */
    if (value && value !== 'normal') {
      const match = String(value)
        .trim()
        .match(/^(\d+(?:\.\d+)?|\.\d+)(px|%)?$/)
      setNumericValue(match ? Number(match[1]) : undefined)
      setUnit(match ? ((match[2] ?? '') as 'px' | '%' | '') : '%')
    } else {
      setNumericValue(undefined)
      setUnit('%')
    }
    /* eslint-enable react-hooks/set-state-in-effect */
  }, [value])

  const handleNumberChange = (newValue: number | null) => {
    setNumericValue(newValue ?? undefined)
    if (newValue !== null && newValue !== undefined) {
      onChange(`${newValue}${unit}`)
    } else {
      onChange(undefined)
    }
  }

  const handleUnitChange = (newUnit: string) => {
    const unitValue = newUnit as 'px' | '%' | ''
    setUnit(unitValue)
    if (numericValue !== undefined && numericValue !== null) {
      onChange(`${numericValue}${unitValue}`)
    }
  }

  return (
    <div className="flex items-center gap-1">
      <InputNumber
        size="small"
        value={numericValue}
        onChange={handleNumberChange}
        placeholder={resolvedPlaceholder}
        min={0}
        step={unit === '%' ? 10 : unit === 'px' ? 1 : 0.1}
        className="flex-1"
        style={{ width: 64, minWidth: 48 }}
      />
      <Segmented
        size="small"
        value={unit}
        onChange={handleUnitChange}
        options={[
          { label: '%', value: '%' },
          { label: 'px', value: 'px' },
          { label: '×', value: '' },
        ]}
        style={{ width: 90 }}
      />
    </div>
  )
}

export default LineHeightInput
