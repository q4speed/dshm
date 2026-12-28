import type { ComputedRef, InjectionKey } from 'vue'
export const currentAccountId: InjectionKey<ComputedRef<string | undefined>> =
  Symbol('currentAccountId')
