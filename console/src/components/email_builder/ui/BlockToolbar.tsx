import { DragSource } from '../Library'
import { sample } from '../placement'
import React, { useState } from 'react'
import { Button, Popconfirm, Tooltip, Modal, Input, Radio, Select, App } from 'antd'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faClone, faFloppyDisk, faTrashAlt } from '@fortawesome/free-regular-svg-icons'
import { useLingui } from '@lingui/react/macro'
import type { EmailBlock, SaveOperation, SavedBlock } from '../types'

interface BlockToolbarProps {
  blockId: string
  block?: EmailBlock
  onClone: (blockId: string) => void
  onDelete: (blockId: string) => void
  onSave: (block: EmailBlock, operation: SaveOperation, nameOrId: string) => void
  savedBlocks?: SavedBlock[]
  style?: React.CSSProperties
}

export const BlockToolbar: React.FC<BlockToolbarProps> = ({
  blockId,
  block,
  onClone,
  onDelete,
  onSave,
  savedBlocks,
  style,
}) => {
  const { t } = useLingui()
  const { message } = App.useApp()
  const [saveModalVisible, setSaveModalVisible] = useState(false)
  const [saveBlockName, setSaveBlockName] = useState('')
  const [saveMode, setSaveMode] = useState<'new' | 'update'>('new')
  const [selectedSavedBlockId, setSelectedSavedBlockId] = useState<string>('')
  const [saving, setSaving] = useState(false)

  const handleClone = (e: React.MouseEvent) => {
    e.stopPropagation()
    onClone(blockId)
  }

  const handleDelete = () => {
    onDelete(blockId)
  }

  const handleSaveClick = (e: React.MouseEvent) => {
    e.stopPropagation()
    setSaveModalVisible(true)

    setSaveMode('new')
    setSelectedSavedBlockId('')
    setSaveBlockName(block ? sample(block) || block.type.slice(3) : '')
  }
  const start = React.useContext(DragSource)
  const compatible = (savedBlocks ?? []).filter((saved) => saved.block?.type === block?.type)

  const handleSaveBlock = async () => {
    if (!onSave || !block || saving) return

    message.destroy('block-save-error')
    setSaving(true)

    try {
      if (saveMode === 'new') {
        if (!saveBlockName.trim()) return
        await onSave(block, 'create', saveBlockName.trim())
        message.success(t`Block saved as "${saveBlockName.trim()}"`)
      } else {
        if (!compatible.some((row) => row.id === selectedSavedBlockId)) return
        await onSave(block, 'update', selectedSavedBlockId)
        const selectedBlock = savedBlocks?.find((b) => b.id === selectedSavedBlockId)
        message.success(t`Block "${selectedBlock?.name}" updated`)
      }

      setSaveModalVisible(false)
      setSaveBlockName('')
      setSaveMode('new')
      setSelectedSavedBlockId('')
    } catch (error) {
      message.error({
        key: 'block-save-error',
        content: error instanceof Error ? error.message : t`Failed to save template block`,
      })
    } finally {
      setSaving(false)
    }
  }

  const handleCancelSave = () => {
    setSaveModalVisible(false)
    setSaveBlockName('')
    setSaveMode('new')
    setSelectedSavedBlockId('')
    setSaving(false)
  }

  return (
    <>
      <div
        style={{
          display: 'flex',
          flexDirection: 'column',
          gap: '4px',
          backgroundColor: 'rgba(255, 255, 255, 0.8)',
          boxShadow: '0 0 7px 2px #00000014',
          backdropFilter: 'blur(8px)',
          ...style,
        }}
        onClick={(e) => e.stopPropagation()}
        onMouseDown={(e) => e.stopPropagation()}
      >
        {block && block.type !== 'mj-body' && (
          <span
            role="img"
            aria-label={t`Move block`}
            draggable
            onDragStart={(e) => {
              e.dataTransfer.effectAllowed = 'move'
              e.dataTransfer.setData('text/plain', block.id)
              start({ type: block.type, moving: block.id })
            }}
            onDragEnd={() => start(null)}
            style={{ cursor: 'grab', textAlign: 'center', letterSpacing: 2 }}
          >
            ⠿
          </span>
        )}
        <Tooltip title={t`Clone Block`} placement="left">
          <Button
            type="text"
            size="small"
            icon={<FontAwesomeIcon icon={faClone} />}
            onClick={handleClone}
            style={{
              display: 'flex',
              alignItems: 'center',
              justifyContent: 'center',
              width: '28px',
              height: '28px',
              padding: 0,
            }}
          />
        </Tooltip>
        <Tooltip title={t`Save Block`} placement="left">
          <Button
            type="text"
            size="small"
            aria-label={t`Save Block`}
            icon={<FontAwesomeIcon icon={faFloppyDisk} />}
            onClick={handleSaveClick}
            style={{
              display: 'flex',
              alignItems: 'center',
              justifyContent: 'center',
              width: '28px',
              height: '28px',
              padding: 0,
            }}
          />
        </Tooltip>
        <Tooltip title={t`Delete Block`} placement="left">
          <Popconfirm
            title={t`Are you sure you want to delete this block?`}
            onConfirm={handleDelete}
          >
            <Button
              type="text"
              size="small"
              icon={<FontAwesomeIcon icon={faTrashAlt} />}
              style={{
                display: 'flex',
                alignItems: 'center',
                justifyContent: 'center',
                width: '28px',
                height: '28px',
                padding: 0,
              }}
            />
          </Popconfirm>
        </Tooltip>
      </div>

      {/* Save Block Modal */}
      <Modal
        title={t`Save Block`}
        open={saveModalVisible}
        onOk={() => {
          void handleSaveBlock()
        }}
        confirmLoading={saving}
        onCancel={handleCancelSave}
        okText={saveMode === 'new' ? t`Save` : t`Update`}
        cancelText={t`Cancel`}
        okButtonProps={{
          disabled: saveMode === 'new' ? !saveBlockName.trim() : !selectedSavedBlockId,
          'aria-label': saveMode === 'new' ? t`Save` : t`Update`,
        }}
      >
        {block && (
          <div style={{ marginBottom: 16, fontSize: 12, color: '#666' }}>
            {t`Block type:`} <strong>{block.type}</strong>
          </div>
        )}

        <div style={{ marginBottom: 16 }}>
          <label
            style={{ display: 'block', marginBottom: 8, fontWeight: 500 }}
          >{t`Save Mode`}</label>
          <Radio.Group value={saveMode} onChange={(e) => setSaveMode(e.target.value)}>
            <Radio value="new">{t`Save as new block`}</Radio>
            <Radio value="update" disabled={!compatible.length}>
              {t`Update existing block`}
            </Radio>
          </Radio.Group>
        </div>

        {saveMode === 'new' ? (
          <div style={{ marginBottom: 16 }}>
            <label
              style={{ display: 'block', marginBottom: 8, fontWeight: 500 }}
            >{t`Block Name`}</label>
            <Input
              placeholder={t`Enter a name for this block`}
              value={saveBlockName}
              onChange={(e) => setSaveBlockName(e.target.value)}
              onPressEnter={handleSaveBlock}
            />
          </div>
        ) : (
          <div style={{ marginBottom: 16 }}>
            <label style={{ display: 'block', marginBottom: 8, fontWeight: 500 }}>
              {t`Select Block to Update`}
              <p>{t`Templates already using this block will stay unchanged.`}</p>
            </label>
            <Select
              style={{ width: '100%' }}
              placeholder={t`Choose a saved block to update`}
              value={selectedSavedBlockId}
              onChange={setSelectedSavedBlockId}
              showSearch
              filterOption={(input, option) => {
                if (!option) return false
                return option.label.toLowerCase().indexOf(input.toLowerCase()) >= 0
              }}
              options={
                compatible
                  .sort((a, b) => {
                    const dateA = a.created ? new Date(a.created).getTime() : 0
                    const dateB = b.created ? new Date(b.created).getTime() : 0
                    return dateB - dateA
                  })
                  ?.map((savedBlock) => ({
                    value: savedBlock.id,
                    label: `${savedBlock.name} (${savedBlock.block.type})`,
                  })) || []
              }
            />
          </div>
        )}
      </Modal>
    </>
  )
}
