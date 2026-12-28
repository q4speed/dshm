import { request } from './http'
import type { components, paths } from './schema'
type Health = components['schemas']['Health']
const path = '/api/v1/health/ready' satisfies keyof paths
export const isHealthy = (value: unknown): value is Health =>
  typeof value === 'object' && value !== null && 'status' in value && value.status === 'ok'
export const checkReadiness = (signal?: AbortSignal) => request('GET', path, isHealthy, { signal })
