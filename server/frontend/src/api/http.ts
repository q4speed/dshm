import axios from 'axios'
import type { components } from './schema'

const transport = axios.create({ timeout: 12000, allowAbsoluteUrls: false })
type Failure = components['schemas']['Failure']

export class ApiError extends Error {
  constructor(
    readonly status: number,
    readonly code: string,
    readonly requestId?: string,
    readonly field?: string,
  ) {
    super(code)
  }
}

export function record(x: unknown): x is Record<string, unknown> {
  return typeof x === 'object' && x !== null && !Array.isArray(x)
}

export function success(x: unknown): x is { ok: true } {
  return record(x) && x.ok === true
}

function failure(input: unknown): input is Failure {
  return record(input) && typeof input.code === 'string' && typeof input.requestId === 'string'
}

type Method = 'GET' | 'POST' | 'PUT' | 'PATCH' | 'DELETE'
export async function request<T>(
  method: Method,
  path: `/api/v1/${string}`,
  valid: (body: unknown) => body is T,
  options: {
    signal?: AbortSignal
    revision?: number
    data?: unknown
    params?: Record<string, string | number | boolean>
  } = {},
): Promise<T> {
  try {
    const { data } = await transport.request<unknown>({
      url: path,
      method,
      signal: options.signal,
      data: options.data,
      params: options.params,
      headers: {
        ...(method === 'GET' ? {} : { 'X-DSH-Request': '1' }),
        ...(options.revision ? { 'If-Match': JSON.stringify(String(options.revision)) } : {}),
      },
    })
    if (!valid(data)) throw new ApiError(0, 'invalid_response')
    return data
  } catch (err) {
    if (!axios.isAxiosError<unknown>(err) || axios.isCancel(err)) throw err
    const status = err.response?.status ?? 0
    const data = err.response?.data
    if (
      status === 401 &&
      path.startsWith('/api/v1/admin/') &&
      !path.endsWith('/sessions') &&
      !path.endsWith('/setup')
    )
      window.dispatchEvent(new Event('dsh:unauthorized'))
    if (failure(data)) {
      const fields = 'fieldErrors' in data ? data.fieldErrors : undefined
      const first = Array.isArray(fields) ? fields[0] : undefined
      const field = record(first) && typeof first.field === 'string' ? first.field : undefined
      throw new ApiError(status, data.code, data.requestId, field)
    }
    throw new ApiError(status, status ? 'unexpected_response' : 'network_error')
  }
}
