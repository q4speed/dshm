import { ref, watch } from 'vue'

// Store only hidden column keys, so new columns will be visible after an upgrade.
export function useTableColumns(
  table: string,
  accountId: string | undefined,
  columns: Record<string, string>,
) {
  const all = Object.keys(columns)
  const visible = ref(all)
  if (!accountId) return visible
  const key = ['1panel-dsh', 'hidden-columns', table, accountId].join(':')
  try {
    const hidden: unknown = JSON.parse(localStorage.getItem(key) ?? '[]')
    if (Array.isArray(hidden)) visible.value = all.filter((column) => !hidden.includes(column))
  } catch {
    // Storage may be disabled by the browser or contain obsolete data.
  }
  watch(visible, (next) => {
    const hidden = all.filter((column) => !next.includes(column))
    try {
      if (hidden.length) localStorage.setItem(key, JSON.stringify(hidden))
      else localStorage.removeItem(key)
    } catch {
      // Selection still works for this page when preferences cannot be saved.
    }
  })
  return visible
}
