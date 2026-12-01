export type FrontendConfig = {
  apiPrefix: string
  notesEnabled: boolean
}

export type Note = {
  id: number
  title: string
  content: string
  updated_at: string
}

export type NoteDraft = Pick<Note, 'title' | 'content'>
export type NotePage = { data: Note[]; total: number; page: number; page_size: number }
export type Readiness = { status: string; checks: Record<string, string> }
export type Version = { version: string; commit: string; build_time: string }

type Envelope<T> = { code: number; msg: string; data: T }

const origin = import.meta.env.DEV ? '/__backend' : ''

const messages: Record<string, string> = {
  'database is unavailable': '数据库暂不可用',
  'database operation timed out': '数据库操作超时，请重试',
  'dependency is unavailable': '部分服务依赖尚未就绪',
  'note not found': '这条笔记已不存在',
}

async function request<T>(path: string, options?: RequestInit): Promise<T> {
  const response = await fetch(origin + path, options)
  if (!response.headers.get('content-type')?.includes('application/json')) {
    throw new Error('无法读取服务响应，请检查连接。')
  }
  const result = await response.json()
  if (!response.ok) {
    throw new Error(messages[result.msg] ?? '请求失败（' + response.status + '）')
  }
  return result as T
}

export function loadConfig(signal: AbortSignal) {
  return request<FrontendConfig>('/frontend-config.json', { signal })
}

export function readiness(signal: AbortSignal) {
  return request<Envelope<Readiness>>('/ready', { signal }).then((body) => body.data)
}

export function version(signal: AbortSignal) {
  return request<Envelope<Version>>('/version', { signal }).then((body) => body.data)
}

export function notes(prefix: string, page: number, size: number, signal: AbortSignal) {
  return request<NotePage>(prefix + '/notes?page=' + page + '&page_size=' + size, { signal })
}

export function saveNote(prefix: string, draft: NoteDraft, id?: number) {
  return request<Envelope<Note>>(prefix + (id === undefined ? '/notes' : '/notes/' + id), {
    method: id === undefined ? 'POST' : 'PUT',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(draft),
  })
}

export function deleteNote(prefix: string, id: number) {
  return request<Envelope<null>>(prefix + '/notes/' + id, { method: 'DELETE' })
}

export function describeError(error: unknown) {
  return error instanceof Error && !(error instanceof TypeError) ? error.message : '无法连接服务，请重试。'
}
