import { expect, it } from 'vitest'
import { displayName, formalPassword, newLoginName } from '@/modules/identity/validation'
import cases from '../fixtures/identity/validation.json'

it.each(cases)('uses shared identity rules for $field (case %#)', (sample) => {
  const { field, input, value, confirm, error } = sample
  const actual =
    field === 'password'
      ? formalPassword(input, confirm ?? input)
      : field === 'loginName'
        ? newLoginName(input)
        : displayName(input)
  expect(actual).toEqual(error ? { error } : { value })
})
