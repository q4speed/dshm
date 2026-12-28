import type { Component } from 'vue'

export const groups = ['system', 'resources', 'analysis', 'operations'] as const
type Group = (typeof groups)[number]
export interface NavigationItem {
  id: string
  group: Group
  order: number
  label: string
  icon: Component
  // Pages are loaded on demand. Omit the loader only during layout development.
  view?: () => Promise<{ default: Component }>
}
export interface Feature {
  items: NavigationItem[]
  messages: Record<string, string>
}
