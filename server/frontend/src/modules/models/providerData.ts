import {
  api,
  type Change,
  type ModelData,
  type Probe,
  type ProviderData,
} from '@/api/models/providers'
import { address, inputs, levels, normalize, type Provider, type Row } from './profiles'

export function fromServer(x: ProviderData): Provider {
  return {
    id: x.providerKey,
    providerId: x.providerId,
    revision: x.revision,
    kind: x.kind,
    displayName: x.displayName,
    hasKey: x.hasKey,
    api: x.config.api,
    baseURL: x.config.baseURL,
    enabled: x.enabled,
    updated: Date.parse(x.updatedAt),
    retryPolicy: x.config.retryPolicy,
    models: x.config.models.map(({ enabled, ...row }) => ({
      ...row,
      disabled: !enabled,
      reasoningEfforts: row.reasoningEfforts
        ? Object.fromEntries(
            Object.entries(row.reasoningEfforts).sort(
              ([a], [b]) => levels.indexOf(a) - levels.indexOf(b),
            ),
          )
        : undefined,
    })),
  }
}

function credential(p: Provider, secret: string): Pick<Probe, 'keyAction' | 'apiKey'> {
  const apiKey = secret.trim()
  if (apiKey) return { keyAction: 'replace', apiKey }
  return { keyAction: p.hasKey ? 'keep' : 'clear' }
}
export function runProbe(p: Provider, secret: string, modelKey?: string, signal?: AbortSignal) {
  return api.probe(
    {
      providerId: p.providerId,
      providerKey: p.id,
      kind: p.kind,
      api: p.api,
      baseURL: address(p),
      ...credential(p, secret),
      modelKey,
    },
    p.revision,
    signal,
  )
}
export type ModelProbe = (id?: string, signal?: AbortSignal) => ReturnType<typeof runProbe>

export function serialize(p: Provider, secret: string, current?: Provider): Change {
  const before = current?.models ?? []
  const byId = new Map(before.map((m) => [m.id, m.uuid]))
  const retained = new Set<string>()
  const models = p.models.map((row): ModelData => {
    const m = normalize(row)
    const uuid = row.uuid ?? byId.get(m.id)
    if (uuid) retained.add(uuid)
    return {
      ...m,
      uuid,
      enabled: !row.disabled,
      input: inputs(row).map((v) => (v === 'image' ? 'image' : 'text')),
    }
  })
  return {
    providerKey: p.id,
    kind: p.kind,
    displayName: p.displayName.trim(),
    enabled: p.enabled,
    config: { models, api: p.api, baseURL: address(p), retryPolicy: p.retryPolicy },
    ...credential(p, secret),
    removedModelIds: before.flatMap((m) => (m.uuid && !retained.has(m.uuid) ? [m.uuid] : [])),
  }
}

export function comparable(rows: Row[]) {
  return JSON.stringify(
    rows.map((row) => {
      const m = normalize(row)
      return [
        m.id,
        m.name,
        m.contextWindow,
        m.maxTokens,
        inputs(row).slice().sort(),
        !!row.disabled,
        Object.entries(m.reasoningEfforts ?? {}).sort(([a], [b]) => a.localeCompare(b)),
        m.description,
        m.systemPromptUpdate,
        m.toolUpdate,
      ]
    }),
  )
}
