import { api } from '../../services/api/client'

interface Entry {
  key: string
  size: number
  last_modified: string
}
interface Listing {
  objects: Entry[]
  capped: boolean
  cut_short: boolean
}
interface Counts {
  deleted: number
  failed: number
}
export async function listFiles(workspace_id: string) {
  const result = await api.get<Listing>('/api/files.list?' + new URLSearchParams({ workspace_id }))
  // Buckets can contain nested keys without a marker for each parent.
  const objects = new Map(result.objects.map((item) => [item.key, item]))
  for (const row of result.objects) {
    let i = row.key.indexOf('/')
    while (i > 0) {
      const key = row.key.slice(0, i + 1)
      if (!objects.has(key)) objects.set(key, { ...row, key, size: 0 })
      i = row.key.indexOf('/', i + 1)
    }
  }
  return { ...result, objects: [...objects.values()] }
}

export function deleteFiles(workspace_id: string, keys: string[], folder: boolean) {
  return folder
    ? api.post<Counts>('/api/files.deleteFolder', { workspace_id, prefix: keys[0] })
    : api.post<Counts>('/api/files.delete', { workspace_id, keys })
}

export async function uploadFile(
  workspace_id: string,
  key: string,
  file: File,
  signal?: AbortSignal
) {
  const { url, headers } = await api.post<{ url: string; headers: Record<string, string> }>(
    '/api/files.presignUpload',
    { workspace_id, key, size: file.size, content_type: file.type || 'application/octet-stream' }
  )
  const result = await fetch(url, {
    headers,
    method: 'PUT',
    body: file,
    signal,
    credentials: 'omit',
    redirect: 'error',
    referrerPolicy: 'no-referrer'
  })
  if (!result.ok) throw new Error('HTTP ' + result.status)
}
