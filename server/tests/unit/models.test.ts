import { expect, it } from 'vitest'
import {
  duplicateModelIds,
  rowError,
  loadCatalog,
  newProvider,
  settings,
  type Provider,
} from '@/modules/models/profiles'
import { comparable, serialize, fromServer } from '@/modules/models/providerData'
import type { Catalog } from '@/api/models/providers'

const catalog: Catalog = {
  version: 'fixture',
  protocols: { 'openai-completions': 'OpenAI Chat Completions' },
  reservedIds: ['vendor'],
  catalog: [
    {
      id: 'vendor',
      name: 'Vendor',
      env: [],
      api: 'openai-completions',
      builtin: false,
      baseURL: 'https://vendor.example/v1',
      models: [{ id: 'alpha' }, { id: 'beta' }],
    },
  ],
}
it('starts with no models and includes only explicit selections from a preset', () => {
  loadCatalog(catalog)
  const draft = newProvider('vendor')
  expect(draft.models).toEqual([])
  expect(serialize(draft, 'secret').config.models).toEqual([])
  expect(settings([draft])).toEqual({})
  draft.models.push({ id: 'beta' })
  expect(serialize(draft, 'secret').config.models.map((m) => m.id)).toEqual(['beta'])
  expect(newProvider('vendor').models).toEqual([])
  expect(newProvider('lab', true).models).toEqual([])
})
it('keeps management IDs in storage and strips them from DSH previews', () => {
  loadCatalog(catalog)
  const p: Provider = {
    ...newProvider('vendor'),
    hasKey: true,
    models: [
      { id: 'alpha', uuid: 'a', contextWindow: '1M', maxTokens: '256K' },
      { id: 'beta', uuid: 'b', disabled: true },
    ],
  }
  const request = serialize(p, '', p)
  expect(request.config.models[0]).toMatchObject({
    uuid: 'a',
    enabled: true,
    contextWindow: 1000000,
    maxTokens: 256000,
  })
  expect(request.keyAction).toBe('keep')
  expect(request.apiKey).toBeUndefined()
  expect(settings([p])).toEqual({
    'llm-pi-ai': {
      providers: {
        vendor: {
          displayName: 'Vendor',
          api: 'openai-completions',
          apiKeyEnv: 'VENDOR_API_KEY',
          baseURL: catalog.catalog[0]!.baseURL,
          models: [{ id: 'alpha', contextWindow: 1000000, maxTokens: 256000 }],
        },
      },
    },
  })
  expect(settings([{ ...p, enabled: false }])).toEqual({})
  const restored = serialize({ ...p, models: catalog.catalog[0]!.models }, 'new-value', p)
  expect(restored.config.models.map((x) => x.uuid)).toEqual(['a', 'b'])
  expect(restored.keyAction).toBe('replace')
  const changed = serialize({ ...p, models: [{ id: 'alpha', uuid: 'a' }] }, '', p)
  expect(changed.removedModelIds).toEqual(['b'])
})
it('compares normalized defaults and sorts reasoning levels after a JSONB round trip', () => {
  expect(comparable([{ id: 'a', uuid: 'one', contextWindow: '128K' }])).toBe(
    comparable([{ id: 'a', uuid: 'two', contextWindow: 128000, input: ['text'] }]),
  )
  expect(comparable([{ id: 'a' }])).not.toBe(comparable([{ id: 'a', disabled: true }]))
  const p = fromServer({
    providerId: 'p',
    providerKey: 'local',
    enabled: true,
    kind: 'custom',
    displayName: '',
    hasKey: false,
    createdAt: '2026-01-01',
    updatedAt: '2026-01-01',
    revision: 1,
    config: {
      api: 'openai-responses',
      baseURL: 'https://test.example/v1',
      models: [
        {
          id: 'a',
          uuid: 'one',
          enabled: true,
          input: ['text'],
          reasoningEfforts: { xhigh: 'x', high: 'h', off: null, low: 'lo' },
        },
      ],
    },
  })
  expect(Object.keys(p.models?.[0]?.reasoningEfforts ?? {})).toEqual([
    'off',
    'low',
    'high',
    'xhigh',
  ])
})

it('flags all duplicate model IDs even when the whitespace differs', () => {
  const rows = [{ id: 'first' }, { id: ' first ' }, { id: 'other' }]
  const duplicates = duplicateModelIds(rows)
  expect(rows.map((row) => rowError(row, duplicates))).toEqual([
    '同一提供商内的模型 ID 不能重复',
    '同一提供商内的模型 ID 不能重复',
    '',
  ])
})

it('retains IDs for reselected models and removes only missing IDs', () => {
  const previous = {
    ...newProvider('lab', true),
    models: [
      { id: 'alpha', uuid: 'a' },
      { id: 'beta', uuid: 'b' },
    ],
  }
  const draft = { ...previous, models: [{ id: ' beta ' }, { id: 'gamma' }] }
  const change = serialize(draft, '', previous)
  expect(change.config.models.map((m) => m.uuid)).toEqual(['b', undefined])
  expect(change.removedModelIds).toEqual(['a'])
})
