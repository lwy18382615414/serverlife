// fetch 封装：自动带 cookie、CSRF header，解析后端统一 envelope。
//
// 调用方拿到 Promise<ApiResult<T>>，data 字段是后端 data 内容；page 字段在游标列表时存在。
// 非 2xx 响应统一抛出 ApiError，调用方可 instanceof 判定具体错误码。

import type { ErrorResponse, Page, SuccessResponse } from '@/types/api'

const API_PREFIX = '/api/v1'
const CSRF_COOKIE = 'serverlite_csrf'
const CSRF_HEADER = 'X-CSRF-Token'

export class ApiError extends Error {
  readonly status: number
  readonly code: string
  readonly details?: unknown

  constructor(status: number, code: string, message: string, details?: unknown) {
    super(message)
    this.name = 'ApiError'
    this.status = status
    this.code = code
    this.details = details
  }
}

export interface ApiResult<T> {
  data: T
  page?: Page
}

export interface RequestOptions {
  query?: Record<string, string | number | undefined | null>
  body?: unknown
  signal?: AbortSignal
}

export async function apiRequest<T>(
  method: string,
  path: string,
  options: RequestOptions = {},
): Promise<ApiResult<T>> {
  const url = buildUrl(path, options.query)
  const headers = new Headers({ Accept: 'application/json' })

  let body: BodyInit | undefined
  if (options.body !== undefined) {
    headers.set('Content-Type', 'application/json')
    body = JSON.stringify(options.body)
  }

  if (method !== 'GET' && method !== 'HEAD') {
    const csrf = readCookie(CSRF_COOKIE)
    if (csrf) headers.set(CSRF_HEADER, csrf)
  }

  let response: Response
  try {
    response = await fetch(url, {
      method,
      headers,
      body,
      credentials: 'include',
      signal: options.signal,
    })
  } catch (err) {
    throw new ApiError(0, 'NETWORK_ERROR', '无法连接到 ServerLite 后端', err)
  }

  return await parseResponse<T>(response)
}

export const api = {
  get: <T>(path: string, options?: Omit<RequestOptions, 'body'>) =>
    apiRequest<T>('GET', path, options),
  post: <T>(path: string, body?: unknown, options?: RequestOptions) =>
    apiRequest<T>('POST', path, { ...options, body }),
  patch: <T>(path: string, body?: unknown, options?: RequestOptions) =>
    apiRequest<T>('PATCH', path, { ...options, body }),
  delete: <T>(path: string, options?: RequestOptions) =>
    apiRequest<T>('DELETE', path, options),
}

async function parseResponse<T>(response: Response): Promise<ApiResult<T>> {
  const text = await response.text()
  let payload: unknown = undefined
  if (text) {
    try {
      payload = JSON.parse(text)
    } catch {
      throw new ApiError(response.status, 'INVALID_JSON', '服务端返回的内容不是合法 JSON')
    }
  }

  if (!response.ok) {
    const err = (payload as ErrorResponse | undefined)?.error
    throw new ApiError(
      response.status,
      err?.code ?? 'UNKNOWN',
      err?.message ?? `请求失败 (${response.status})`,
      err?.details,
    )
  }

  const success = payload as SuccessResponse<T> | undefined
  if (!success || !('data' in success)) {
    throw new ApiError(response.status, 'INVALID_RESPONSE', '服务端响应缺少 data 字段')
  }
  return { data: success.data, page: success.page }
}

function buildUrl(path: string, query?: RequestOptions['query']): string {
  const normalized = path.startsWith('/') ? path : `/${path}`
  let url = `${API_PREFIX}${normalized}`
  if (query) {
    const params = new URLSearchParams()
    for (const [key, value] of Object.entries(query)) {
      if (value === undefined || value === null || value === '') continue
      params.append(key, String(value))
    }
    const qs = params.toString()
    if (qs) url += `?${qs}`
  }
  return url
}

function readCookie(name: string): string {
  const prefix = `${name}=`
  for (const part of document.cookie.split(';')) {
    const trimmed = part.trim()
    if (trimmed.startsWith(prefix)) {
      return decodeURIComponent(trimmed.slice(prefix.length))
    }
  }
  return ''
}
